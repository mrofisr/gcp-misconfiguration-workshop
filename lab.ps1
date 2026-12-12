<#
  Workshop commands for Windows without WSL. Each target is a port of the
  Makefile target with the same name; the Makefile stays the source of truth.
  When you change a participant target in the Makefile, change it here too
  (make check:local guards the target names and catalog IDs).

    .\lab.ps1                     list the commands
    .\lab.ps1 check:doctor        am I ready?
    .\lab.ps1 lab:apply           create my lab
    .\lab.ps1 lab:score           how many misconfigurations have I fixed?

  Targets that change Google Cloud ask you to type your project ID first.
  Add -Yes to skip that prompt; the project check still runs.

  Runs on Windows PowerShell 5.1 and PowerShell 7. Keep this file ASCII only:
  Windows PowerShell 5.1 misreads UTF-8 without a BOM.
#>
param(
  [Parameter(Position = 0)][string]$Target = 'help',
  [string]$Id = '',
  [switch]$Yes
)

Set-StrictMode -Version 2
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
try {
  [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
} catch { }
Set-Location -LiteralPath $PSScriptRoot

$Self = '.\lab.ps1'
$TfDir = 'terraform'
$AppDir = 'app'
$TfVars = 'terraform/terraform.tfvars'
$SkillDir = '.agents/skills/cloud-inspector'
$ComposeFile = 'docker-compose.dev.yaml'
$AppName = 'doc-portal'

# The six catalog findings, in teaching order. Keep in sync with CATALOG_IDS
# in the Makefile (make check:local guards it).
$CatalogIds = @('GCS-1', 'GCS-2', 'IAM-1', 'IAM-2', 'SM-1', 'AR-1')

$MaintainerTargets = @('check:local', 'check:solution', 'terraform:init', 'terraform:fmt',
  'terraform:validate', 'terraform:apply', 'terraform:destroy', 'terraform:outputs',
  'app:fmt', 'app:test', 'app:build', 'app:deploy')

# ------------------------------------------------------------------ output

$script:Failures = 0
function Say([string]$Text) { [Console]::Out.WriteLine($Text) }
function Log-Info([string]$Text) { Say "INFO  $Text" }
function Log-Ok([string]$Text) { Say "PASS  $Text" }
function Log-Warn([string]$Text) { Say "WARN  $Text" }
function Log-Fail([string]$Text) {
  [Console]::Error.WriteLine("FAIL  $Text")
  $script:Failures++
}

# ------------------------------------------------------------ native tools

$IsWindowsHost = ($env:OS -eq 'Windows_NT')

function Resolve-Exe([string]$Name) {
  $names = @($Name)
  if ($IsWindowsHost) { $names = @("$Name.exe", "$Name.cmd", "$Name.bat", $Name) }
  foreach ($n in $names) {
    $c = Get-Command $n -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
    if ($c) { return $c.Path }
  }
  return $null
}

function Test-Cmd([string]$Name) {
  if (Resolve-Exe $Name) { return $true }
  return [bool](Get-Command $Name -ErrorAction SilentlyContinue)
}

# cmd.exe re-parses the arguments of a .cmd file such as gcloud.cmd, and an
# unquoted ( or ) can break it. Quote such arguments for batch files only.
function Format-Args([string]$Exe, [string[]]$Arguments) {
  if ($Exe -notmatch '\.(cmd|bat)$') { return $Arguments }
  $out = @()
  foreach ($a in $Arguments) {
    if ($a -eq '') { $out += '""' }
    elseif ($a -match '[\s()]' -and -not $a.StartsWith('"')) { $out += '"' + $a + '"' }
    else { $out += $a }
  }
  return $out
}

# Runs a tool. Captured mode returns stdout lines and drops stderr; -Stream
# shows everything as it runs. Always returns @{ Out; Code }.
function Invoke-Tool {
  param([string]$Name, [string[]]$Arguments, [switch]$Stream)
  $exe = Resolve-Exe $Name
  if (-not $exe) { return [pscustomobject]@{ Out = @(); Code = 127 } }
  $argv = @(Format-Args $exe $Arguments)
  $old = $ErrorActionPreference
  $ErrorActionPreference = 'Continue'
  try {
    if ($Stream) {
      & $exe @argv | Out-Host
      $out = @()
    } else {
      $out = @(& $exe @argv 2>$null | ForEach-Object { "$_" })
    }
    $code = $LASTEXITCODE
  } finally {
    $ErrorActionPreference = $old
  }
  return [pscustomobject]@{ Out = $out; Code = $code }
}

function Tf([string[]]$Arguments, [switch]$Stream) {
  return Invoke-Tool -Name 'terraform' -Arguments (@("-chdir=$TfDir") + $Arguments) -Stream:$Stream
}

function Gcloud([string[]]$Arguments, [switch]$Stream) {
  return Invoke-Tool -Name 'gcloud' -Arguments $Arguments -Stream:$Stream
}

function First-Line($Result) {
  if (@($Result.Out).Count -gt 0) { return [string]$Result.Out[0] }
  return ''
}

function Tf-Out([string]$Name) {
  $r = Tf @('output', '-raw', $Name)
  if ($r.Code -ne 0) { return '' }
  return (@($r.Out) -join "`n")
}

function Http-Get([string]$Uri, [hashtable]$Headers = @{}) {
  try {
    $r = Invoke-WebRequest -Uri $Uri -Headers $Headers -UseBasicParsing -ErrorAction Stop
    $body = $r.Content
    if ($body -is [byte[]]) { $body = [Text.Encoding]::UTF8.GetString($body) }
    return [pscustomobject]@{ Code = [int]$r.StatusCode; Body = [string]$body }
  } catch {
    $ex = $_.Exception
    if ($ex.PSObject.Properties['Response'] -and $ex.Response) {
      return [pscustomobject]@{ Code = [int]$ex.Response.StatusCode; Body = '' }
    }
    return [pscustomobject]@{ Code = 0; Body = '' }
  }
}

# ------------------------------------------------------------------ config

# Terraform reads terraform.tfvars itself; read the same two values here.
function Tf-Var([string]$Name) {
  if (-not (Test-Path -LiteralPath $TfVars)) { return '' }
  foreach ($line in Get-Content -LiteralPath $TfVars) {
    if ($line -match "^\s*$Name\s*=") {
      return ($line -replace '^[^=]*=\s*"?([^"]*)"?.*$', '$1')
    }
  }
  return ''
}

$ProjectId = Tf-Var 'project_id'
$Region = Tf-Var 'region'
if (-not $Region) { $Region = 'us-central1' }

function Require-Config {
  if (-not (Test-Path -LiteralPath $TfVars)) {
    Log-Fail "Lab settings are missing. Copy $TfDir/terraform.tfvars.example to $TfVars and set project_id."
    exit 1
  }
  if (-not $ProjectId -or $ProjectId -eq 'your-workshop-project-id') {
    Log-Fail "project_id is not set in $TfVars. Set it to your workshop project ID."
    exit 1
  }
}

# Signed in, and gcloud points at the lab project. Never prompts.
function Require-Lab {
  Require-Config
  if (-not (Test-Cmd 'gcloud')) {
    Log-Fail 'gcloud is not installed. Install it: https://cloud.google.com/sdk/docs/install'
    exit 1
  }
  $account = First-Line (Gcloud @('auth', 'list', '--filter=status:ACTIVE', '--format=value(account)'))
  if (-not $account) {
    Log-Fail 'gcloud is not signed in. Run: gcloud auth login'
    exit 1
  }
  $active = First-Line (Gcloud @('config', 'get-value', 'project'))
  if ($active -ne $ProjectId) {
    Log-Fail "gcloud is using project '$active' but your lab project is '$ProjectId'. Run: gcloud config set project $ProjectId"
    exit 1
  }
}

# Lab facts from Terraform outputs. Stops when the lab is not applied yet.
function Load-Lab {
  Require-Config
  if (-not (Test-Path -LiteralPath (Join-Path $TfDir '.terraform'))) { [void](Tf @('init', '-input=false')) }
  $lab = [ordered]@{}
  $lab.docs_bucket = Tf-Out 'docs_bucket'
  if (-not $lab.docs_bucket) {
    Log-Fail "Your lab is not applied yet. Run: $Self lab:apply"
    exit 1
  }
  $lab.service_name = Tf-Out 'service_name'
  $lab.service_url = Tf-Out 'service_url'
  $lab.build_bucket = Tf-Out 'build_bucket'
  $lab.runtime_sa = Tf-Out 'runtime_service_account'
  $lab.build_sa = Tf-Out 'build_service_account'
  $lab.secret_name = Tf-Out 'secret_name'
  $lab.repository = Tf-Out 'repository'
  $lab.image = Tf-Out 'image'
  return [pscustomobject]$lab
}

function Confirm-Change([string]$Action, [string]$Effect) {
  Say ''
  Say "About to $Action in your project $ProjectId (region $Region)."
  Say "Effect: $Effect"
  Say 'Cost: a few cents at most from your $5 credit; Cloud Run scales to zero.'
  if ($Yes) {
    Log-Warn '-Yes: typing prompt skipped; the project check still ran'
    return
  }
  [Console]::Out.Write('Type your project ID to continue: ')
  $answer = [Console]::ReadLine()
  if ($null -eq $answer) { $answer = '' }
  if ($answer.Trim() -ne $ProjectId) {
    Log-Info 'Cancelled. Nothing was changed.'
    exit 1
  }
}

function Assert-Ok($Result, [string]$What) {
  if ($Result.Code -ne 0) {
    Log-Fail "$What failed (exit code $($Result.Code))"
    exit 1
  }
}

# Build the image in Cloud Build as the build robot, then roll it out.
function Build-And-Deploy($Lab) {
  Log-Info 'building the portal image in Cloud Build (2-3 minutes)'
  Assert-Ok (Gcloud -Stream @('builds', 'submit', $AppDir, "--project=$ProjectId", "--region=$Region",
      "--tag=$($Lab.image)",
      "--service-account=projects/$ProjectId/serviceAccounts/$($Lab.build_sa)",
      "--gcs-source-staging-dir=gs://$($Lab.build_bucket)/source",
      '--logging=CLOUD_LOGGING_ONLY', '--quiet')) 'gcloud builds submit'
  Log-Info 'rolling out the new image to Cloud Run'
  Assert-Ok (Gcloud -Stream @('run', 'services', 'update', $Lab.service_name, "--project=$ProjectId",
      "--region=$Region", "--image=$($Lab.image)", '--quiet')) 'gcloud run services update'
}

# ----------------------------------------------------------------- targets

function Show-Help {
  Say @"
Workshop commands for PowerShell (run from the repository folder).   [cloud] = changes Google Cloud

Before and during the session
  $Self check:doctor        Check tools, sign-in, project, and billing (read-only)
  $Self lab:apply           [cloud] Create your lab and deploy the portal (one prompt)
  $Self lab:info            Show your lab's names and portal URL (read-only)
  $Self lab:passwords       Show the portal sign-in passwords (don't project it)
  $Self lab:score           Scoreboard: which misconfigurations are fixed (read-only)
  $Self lab:score -Id GCS-1 Check a single finding (read-only)
  $Self attack:bucket       What can a stranger download from the bucket? (read-only)
  $Self attack:registry     Can a stranger list your container images? (read-only)
  $Self terraform:plan      Does Terraform match the cloud? (read-only)
  $Self lab:reset           [cloud] Undo your fixes: back to the fresh, misconfigured lab
  $Self lab:destroy         [cloud] Remove the whole lab

Local development (Docker Desktop only, no Google Cloud)
  $Self dev:up              Run the portal on http://localhost:8080 (Ctrl-C to stop)
  $Self dev:logs            Follow the local portal and emulator logs
  $Self dev:down            Stop the local portal and forget local uploads

Maintainer targets (check:local, terraform:*, app:*) need make (macOS, Linux, or WSL).
Add -Yes to skip the typing prompt. A wrong project always stops the command.
"@
}

function Invoke-CheckDoctor {
  Log-Info 'check:doctor: tools'
  Log-Ok "PowerShell $($PSVersionTable.PSVersion) runs $Self (make is not needed)"
  foreach ($tool in @('gcloud', 'terraform', 'agy')) {
    if (Test-Cmd $tool) { Log-Ok "$tool is installed" } else { Log-Fail "$tool is missing; install it (see README pre-work)" }
  }
  if (Test-Cmd 'terraform') {
    $first = First-Line (Invoke-Tool -Name 'terraform' -Arguments @('version'))
    if ($first -match 'v(\d+)\.(\d+)') {
      $tfVersion = "$($Matches[1]).$($Matches[2])"
      if ([version]"$tfVersion.0" -ge [version]'1.11.0') { Log-Ok "terraform $tfVersion is 1.11 or newer" }
      else { Log-Fail "terraform $tfVersion is too old; install 1.11 or newer" }
    } else {
      Log-Fail 'terraform version could not be read'
    }
  }
  if (Test-Cmd 'git') { Log-Ok 'git is installed' } else { Log-Fail 'git is missing; install Git for Windows (lab:reset needs it)' }
  if (Test-Cmd 'docker') { Log-Ok 'docker is installed (optional, for dev:up)' } else { Log-Warn "docker is missing; optional, only needed for $Self dev:up" }

  Log-Info 'check:doctor: lab files'
  if (Test-Path -LiteralPath "$SkillDir/SKILL.md") { Log-Ok '/cloud-inspector skill is present' } else { Log-Fail "$SkillDir/SKILL.md is missing; re-clone the repository" }
  if (Test-Path -LiteralPath $TfVars) { Log-Ok "$TfVars is present" } else { Log-Fail "$TfVars is missing; copy $TfDir/terraform.tfvars.example and set project_id" }
  if ($ProjectId -and $ProjectId -ne 'your-workshop-project-id') { Log-Ok "project_id is $ProjectId" } else { Log-Fail "project_id is not set in $TfVars" }

  Log-Info 'check:doctor: Google Cloud access'
  if (Test-Cmd 'gcloud') {
    $account = First-Line (Gcloud @('auth', 'list', '--filter=status:ACTIVE', '--format=value(account)'))
    if ($account) { Log-Ok "gcloud is signed in as $account" } else { Log-Fail 'gcloud is not signed in; run: gcloud auth login' }
    if ((Gcloud @('auth', 'application-default', 'print-access-token')).Code -eq 0) { Log-Ok 'Application Default Credentials are available' }
    else { Log-Fail 'Application Default Credentials are missing; run: gcloud auth application-default login' }
    $active = First-Line (Gcloud @('config', 'get-value', 'project'))
    if ($ProjectId -and $active -eq $ProjectId) { Log-Ok 'gcloud uses your lab project' } else { Log-Fail "gcloud uses '$active'; run: gcloud config set project $ProjectId" }
    if ($ProjectId) {
      $billing = First-Line (Gcloud @('billing', 'projects', 'describe', $ProjectId, '--format=value(billingEnabled)', '--quiet'))
      if ($billing -eq 'True') { Log-Ok "billing is enabled on $ProjectId" } else { Log-Fail "billing is not enabled on $ProjectId (or cannot be read); link the billing account that holds your `$5 credit" }
      $parent = First-Line (Gcloud @('projects', 'describe', $ProjectId, '--format=value(parent.type)', '--quiet'))
      if ($parent -eq 'organization') { Log-Warn "$ProjectId belongs to an organization; its policies may block the lab. Use a personal project with no organization." }
      else { Log-Ok "$ProjectId has no parent organization" }
    }
  }

  if ($script:Failures -eq 0) { Log-Ok 'ready: all checks passed' }
  else { Log-Fail "$($script:Failures) check(s) failed"; exit 1 }
}

function Invoke-TerraformPlan {
  Require-Config
  Log-Info 'terraform:plan: comparing Terraform with your cloud (read-only, changes nothing)'
  if (-not (Test-Path -LiteralPath (Join-Path $TfDir '.terraform'))) { [void](Tf @('init', '-input=false')) }
  $r = Tf -Stream @('plan', '-input=false', '-lock=false', '-no-color')
  if ($r.Code -ne 0) { exit $r.Code }
}

function Invoke-LabApply {
  Require-Lab
  Confirm-Change 'create your lab' 'turns on the needed APIs, creates the misconfigured lab, uploads fake documents, and deploys the portal (5-7 minutes)'
  Log-Info 'lab:apply: creating the infrastructure with Terraform'
  Assert-Ok (Tf @('init', '-input=false')) 'terraform init'
  Assert-Ok (Tf -Stream @('apply', '-auto-approve', '-input=false')) 'terraform apply'
  $lab = Load-Lab
  Log-Info 'lab:apply: uploading the fake seed documents'
  Assert-Ok (Gcloud -Stream @('storage', 'cp', 'seed/*', "gs://$($lab.docs_bucket)/", "--project=$ProjectId", '--quiet')) 'gcloud storage cp'
  Build-And-Deploy $lab
  Log-Ok 'lab:apply complete'
  Log-Ok "portal: $($lab.service_url)  (sign in as ayu or bima; passwords: $Self lab:passwords)"
  Log-Info "next: $Self lab:score"
}

function Invoke-LabInfo {
  $lab = Load-Lab
  Say "project: $ProjectId"
  Say "region: $Region"
  Say "portal_url: $($lab.service_url)"
  Say "service_name: $($lab.service_name)"
  Say "docs_bucket: $($lab.docs_bucket)"
  Say "build_bucket: $($lab.build_bucket)"
  Say "runtime_service_account: $($lab.runtime_sa)"
  Say "build_service_account: $($lab.build_sa)"
  Say "secret_name: $($lab.secret_name)"
  Say "repository: $($lab.repository)"
  Say "image: $($lab.image)"
}

# Prints secrets. Kept out of lab:info on purpose: the agent reads lab:info.
function Invoke-LabPasswords {
  $lab = Load-Lab
  $signIn = Tf-Out 'portal_sign_in'
  if (-not $signIn) {
    Log-Fail "Your lab was created before the portal had passwords. Run: $Self lab:apply"
    exit 1
  }
  Log-Warn 'lab:passwords: these are your lab''s sign-in passwords; do not show this on a projector or paste it into a chat'
  Say "portal_url: $($lab.service_url)"
  Say $signIn
}

function Invoke-LabScore {
  Require-Lab
  $lab = Load-Lab
  $P = $ProjectId
  $R = $Region
  $script:Fixed = 0

  function Line([string]$A, [string]$B, [string]$C) { Say ('{0,-7} {1,-5} {2}' -f $A, $B, $C) }
  function Verdict([string]$IdName, [string]$Title, [string]$State, [string]$Detail = '') {
    switch ($State) {
      'yes' { Line $IdName 'PASS' $Title; $script:Fixed++ }
      'no' { Line $IdName 'FAIL' "${Title}: $Detail" }
      default { Line $IdName 'ERROR' "${Title}: could not read it (check your sign-in and project)" }
    }
  }
  # Returns $null when gcloud fails, otherwise the public members joined by commas.
  function Public-Members([string[]]$Cmd) {
    $r = Gcloud ($Cmd + @("--project=$P", '--flatten=bindings[].members', '--format=value(bindings.role,bindings.members)', '--quiet'))
    if ($r.Code -ne 0) { return $null }
    return (@($r.Out | Where-Object { $_ -match '\s(allUsers|allAuthenticatedUsers)$' } | ForEach-Object { $_ -replace "`t", ' ' }) -join ',')
  }
  function Joined($Result, [switch]$Tabs) {
    if ($Result.Code -ne 0) { return $null }
    $lines = @($Result.Out | Where-Object { $_ -ne '' })
    if ($Tabs) { $lines = @($lines | ForEach-Object { $_ -replace "`t", ' ' }) }
    return ($lines -join ',')
  }

  function Check([string]$Which) {
    switch ($Which) {
      'GCS-1' {
        $out = Public-Members @('storage', 'buckets', 'get-iam-policy', "gs://$($lab.docs_bucket)")
        if ($null -eq $out) { Verdict 'GCS-1' 'Documents bucket access' 'error' }
        elseif ($out -eq '') { Verdict 'GCS-1' 'Documents bucket is private' 'yes' }
        else { Verdict 'GCS-1' 'Public documents bucket' 'no' $out }
      }
      'GCS-2' {
        $r = Gcloud @('storage', 'buckets', 'describe', "gs://$($lab.docs_bucket)", "--project=$P", '--format=value(public_access_prevention)', '--quiet')
        if ($r.Code -ne 0) { Verdict 'GCS-2' 'Public access prevention' 'error' }
        else {
          $out = First-Line $r
          if ($out -eq 'enforced') { Verdict 'GCS-2' 'Public access prevention enforced' 'yes' }
          else { Verdict 'GCS-2' 'Public access prevention not enforced' 'no' $out }
        }
      }
      'IAM-1' {
        $out = Joined (Gcloud @('projects', 'get-iam-policy', $P, '--flatten=bindings[].members',
            "--filter=bindings.members=serviceAccount:$($lab.runtime_sa) AND (bindings.role=roles/owner OR bindings.role=roles/editor OR bindings.role=roles/viewer)",
            '--format=value(bindings.role)', '--quiet'))
        if ($null -eq $out) { Verdict 'IAM-1' 'Portal robot role' 'error' }
        elseif ($out -eq '') { Verdict 'IAM-1' 'Portal robot has no project-wide role' 'yes' }
        else { Verdict 'IAM-1' 'Portal robot is project-wide' 'no' $out }
      }
      'IAM-2' {
        $out = Joined -Tabs (Gcloud @('iam', 'service-accounts', 'keys', 'list', "--iam-account=$($lab.runtime_sa)", "--project=$P",
            '--managed-by=user', '--format=value(name.basename(),validBeforeTime)', '--quiet'))
        if ($null -eq $out) { Verdict 'IAM-2' 'Robot keys' 'error' }
        elseif ($out -eq '') { Verdict 'IAM-2' 'Portal robot has no keys' 'yes' }
        else { Verdict 'IAM-2' 'Long-lived robot key' 'no' $out }
      }
      'SM-1' {
        $out = Joined (Gcloud @('projects', 'get-iam-policy', $P, '--flatten=bindings[].members',
            "--filter=bindings.members=serviceAccount:$($lab.runtime_sa) AND bindings.role=roles/secretmanager.secretAccessor",
            '--format=value(bindings.role)', '--quiet'))
        if ($null -eq $out) { Verdict 'SM-1' 'Secret access' 'error' }
        elseif ($out -eq '') { Verdict 'SM-1' 'Portal robot reads only its own secrets' 'yes' }
        else { Verdict 'SM-1' 'Portal robot can read every secret' 'no' $out }
      }
      'AR-1' {
        $out = Public-Members @('artifacts', 'repositories', 'get-iam-policy', $lab.repository, "--location=$R")
        if ($null -eq $out) { Verdict 'AR-1' 'Image repository access' 'error' }
        elseif ($out -eq '') { Verdict 'AR-1' 'Image repository is private' 'yes' }
        else { Verdict 'AR-1' 'Public image repository' 'no' $out }
      }
      'RUN-0' { Line 'RUN-0' 'INFO' 'Portal is public by design: this is the website' }
      'CODIFY' {
        $r = Tf @('plan', '-detailed-exitcode', '-lock=false', '-input=false', '-no-color')
        switch ($r.Code) {
          0 { Line 'CODIFY' 'PASS' 'Terraform matches the cloud (plan: no changes)' }
          2 {
            $changed = @($r.Out | Where-Object { $_ -match '^  # \S+ (will|must)' } | ForEach-Object { ($_.Trim() -split '\s+')[1] }) -join ','
            Line 'CODIFY' 'FAIL' "Terraform would change: $changed"
          }
          default { Line 'CODIFY' 'ERROR' "terraform plan failed; run $Self terraform:plan to see why" }
        }
      }
      default {
        Log-Fail "unknown ID '$Which'; use one of $($CatalogIds -join ' ') RUN-0 CODIFY"
        exit 1
      }
    }
  }

  if ($Id) { Check $Id; exit 0 }
  Say "Lab score for $P"
  foreach ($i in ($CatalogIds + @('RUN-0', 'CODIFY'))) { Check $i }
  Say ('Fixed: {0}/6' -f $script:Fixed)
}

function Invoke-AttackBucket {
  $lab = Load-Lab
  $url = "https://storage.googleapis.com/$($lab.docs_bucket)/anggota-2026.csv"
  Log-Info "attack:bucket: a stranger with no Google account downloads $url"
  $r = Http-Get $url
  if ($r.Code -eq 200) {
    Say 'EXPOSED  HTTP 200: the member list is public. First lines:'
    @($r.Body -split "`n") | Select-Object -First 4 | ForEach-Object { Say ($_.TrimEnd("`r")) }
  } else {
    Say ('BLOCKED  HTTP {0:D3}: strangers cannot read the bucket' -f $r.Code)
  }
}

function Invoke-AttackRegistry {
  $lab = Load-Lab
  $regHost = "$Region-docker.pkg.dev"
  $path = "$ProjectId/$($lab.repository)/portal"
  Log-Info "attack:registry: a stranger with no Google account lists the images in $regHost/$path"
  $token = ''
  $t = Http-Get "https://$regHost/v2/token?service=$regHost&scope=repository:${path}:pull"
  if ($t.Code -eq 200) {
    try { $token = [string](($t.Body | ConvertFrom-Json).token) } catch { $token = '' }
  }
  $r = Http-Get "https://$regHost/v2/$path/tags/list" @{ Authorization = "Bearer $token" }
  if ($r.Code -eq 200) {
    Say 'EXPOSED  HTTP 200: anyone can list and pull your portal image'
  } else {
    Say ('BLOCKED  HTTP {0:D3}: strangers cannot see your images' -f $r.Code)
  }
}

function Invoke-LabReset {
  Require-Lab
  Confirm-Change 'reset your lab' 'restores terraform/*.tf from git (your Terraform edits are lost) and re-applies the misconfigured lab'
  Assert-Ok (Invoke-Tool -Name 'git' -Arguments @('checkout', 'HEAD', '--', "$TfDir/*.tf")) 'git checkout'
  Log-Ok 'Terraform files restored from git'
  Assert-Ok (Tf @('init', '-input=false')) 'terraform init'
  Assert-Ok (Tf -Stream @('apply', '-auto-approve', '-input=false')) 'terraform apply'
  Log-Ok "lab:reset complete: run $Self lab:score (expect Fixed: 0/6)"
}

function Invoke-LabDestroy {
  Require-Lab
  Confirm-Change 'remove your lab' 'deletes the buckets and documents, image repository, secret, robots, and the Cloud Run service'
  Assert-Ok (Tf @('init', '-input=false')) 'terraform init'
  Assert-Ok (Tf -Stream @('destroy', '-auto-approve', '-input=false')) 'terraform destroy'
  Log-Info 'lab:destroy: looking for leftovers'
  $P = $ProjectId; $R = $Region; $N = $AppName
  $script:Leftovers = 0
  function Report([string]$What, [string[]]$Cmd) {
    $r = Gcloud ($Cmd + @("--project=$P", '--quiet'))
    if ($r.Code -eq 0) { Log-Warn "$What still exists"; $script:Leftovers = 1 } else { Log-Ok "$What is gone" }
  }
  Report "bucket gs://$P-$N-docs" @('storage', 'buckets', 'describe', "gs://$P-$N-docs")
  Report "bucket gs://$P-$N-build" @('storage', 'buckets', 'describe', "gs://$P-$N-build")
  Report "Cloud Run service $N" @('run', 'services', 'describe', $N, "--region=$R")
  Report "repository $N" @('artifacts', 'repositories', 'describe', $N, "--location=$R")
  Report "secret $N-session-key" @('secrets', 'describe', "$N-session-key")
  Report "secret $N-accounts" @('secrets', 'describe', "$N-accounts")
  Report "robot $N-app" @('iam', 'service-accounts', 'describe', "$N-app@$P.iam.gserviceaccount.com")
  Report "robot $N-build" @('iam', 'service-accounts', 'describe', "$N-build@$P.iam.gserviceaccount.com")
  if ($script:Leftovers -eq 0) {
    Log-Ok "lab:destroy complete: nothing left. To be 100% sure nothing is billed, you can also delete the project: gcloud projects delete $P"
  } else {
    Log-Fail "lab:destroy finished with leftovers; delete them in the console or run $Self lab:destroy again"
    exit 1
  }
}

function Get-PortalPort {
  if ($env:PORTAL_PORT) { return $env:PORTAL_PORT }
  return '8080'
}

function Invoke-DevUp {
  if (-not (Test-Cmd 'docker')) { Log-Fail 'Docker is not installed; install Docker Desktop with Compose v2'; exit 1 }
  $env:PORTAL_PORT = Get-PortalPort
  Log-Info "dev:up: starting HimaDocs on http://localhost:$($env:PORTAL_PORT) (sign in as ayu or bima; the passwords are on the sign-in page); stop with Ctrl-C"
  Log-Info 'dev:up: saving a file under app/ rebuilds the portal automatically'
  $r = Invoke-Tool -Name 'docker' -Arguments @('compose', '-f', $ComposeFile, 'up', '--build', '--watch') -Stream
  if ($r.Code -ne 0) { exit $r.Code }
}

function Invoke-DevDown {
  $env:PORTAL_PORT = Get-PortalPort
  $r = Invoke-Tool -Name 'docker' -Arguments @('compose', '-f', $ComposeFile, 'down', '-v', '--remove-orphans') -Stream
  if ($r.Code -ne 0) { exit $r.Code }
}

function Invoke-DevLogs {
  $env:PORTAL_PORT = Get-PortalPort
  $r = Invoke-Tool -Name 'docker' -Arguments @('compose', '-f', $ComposeFile, 'logs', '-f') -Stream
  if ($r.Code -ne 0) { exit $r.Code }
}

# ---------------------------------------------------------------- dispatch

$Targets = [ordered]@{
  'help'            = { Show-Help }
  'check:doctor'    = { Invoke-CheckDoctor }
  'lab:apply'       = { Invoke-LabApply }
  'lab:info'        = { Invoke-LabInfo }
  'lab:passwords'   = { Invoke-LabPasswords }
  'lab:score'       = { Invoke-LabScore }
  'attack:bucket'   = { Invoke-AttackBucket }
  'attack:registry' = { Invoke-AttackRegistry }
  'terraform:plan'  = { Invoke-TerraformPlan }
  'lab:reset'       = { Invoke-LabReset }
  'lab:destroy'     = { Invoke-LabDestroy }
  'dev:up'          = { Invoke-DevUp }
  'dev:down'        = { Invoke-DevDown }
  'dev:logs'        = { Invoke-DevLogs }
}

if ($Targets.Contains($Target)) {
  & $Targets[$Target]
  exit 0
}
if ($MaintainerTargets -contains $Target) {
  Log-Fail "$Target is a maintainer target and needs make (macOS, Linux, or WSL)"
  exit 1
}
Log-Fail "unknown target '$Target'; run $Self help"
exit 1
