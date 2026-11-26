param(
    [Parameter(Mandatory = $true, Position = 0)]
    [string]$ExecutablePath,

    [ValidateRange(30, 600)]
    [int]$StartupTimeoutSeconds = 120
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'

$resolvedExe = (Resolve-Path -LiteralPath $ExecutablePath).Path
if (-not (Test-Path -LiteralPath $resolvedExe -PathType Leaf)) {
    throw 'The supplied server executable does not exist.'
}

$startedAt = [DateTimeOffset]::UtcNow
$testRoot = Join-Path ([IO.Path]::GetTempPath()) ('cloudreve-smoke-' + [Guid]::NewGuid().ToString('N'))
$runtimeDir = Join-Path $testRoot 'runtime'
$reportPath = Join-Path $testRoot 'report.json'
$runtimeExe = Join-Path $runtimeDir 'cloudreve.exe'
$configPath = Join-Path $runtimeDir 'conf.ini'
$databasePath = Join-Path $runtimeDir 'data\smoke.db'
$stdoutPath = Join-Path $runtimeDir 'server.stdout.log'
$stderrPath = Join-Path $runtimeDir 'server.stderr.log'
$script:CurrentTest = ''
$script:TestResults = [System.Collections.Generic.List[object]]::new()
$script:ServerProcess = $null
$script:ServerStopped = $true
$script:HttpClient = $null
$script:Failure = $null
$script:FailureDetail = $null
$script:BaseUrl = $null
$script:BackendVersion = $null
$script:FrontendVersion = $null
$script:TemporaryOverrides = @{}

function Add-TestResult {
    param(
        [Parameter(Mandatory = $true)][string]$Name,
        [Parameter(Mandatory = $true)][ValidateSet('passed', 'failed')][string]$Status,
        [Parameter(Mandatory = $true)][string]$Detail
    )

    $script:TestResults.Add([ordered]@{
        name   = $Name
        status = $Status
        detail = $Detail
    })
}

function Get-FreeLoopbackPort {
    do {
        $listener = [System.Net.Sockets.TcpListener]::new([Net.IPAddress]::Loopback, 0)
        $listener.Start()
        try {
            $port = ([Net.IPEndPoint]$listener.LocalEndpoint).Port
        }
        finally {
            $listener.Stop()
        }
    } while ($port -eq 5212)

    return $port
}

function Invoke-Http {
    param(
        [Parameter(Mandatory = $true)][string]$Method,
        [Parameter(Mandatory = $true)][string]$Path,
        [string]$Token,
        [hashtable]$JsonBody,
        [byte[]]$Bytes,
        [int[]]$ExpectedStatus = @(200),
        [switch]$BinaryResponse
    )

    $target = [Uri]::new([Uri]$script:BaseUrl, $Path)
    $request = [System.Net.Http.HttpRequestMessage]::new([System.Net.Http.HttpMethod]::new($Method), $target)
    $response = $null
    try {
        if ($Token) {
            $request.Headers.Authorization = [System.Net.Http.Headers.AuthenticationHeaderValue]::new('Bearer', $Token)
        }

        if ($PSBoundParameters.ContainsKey('JsonBody')) {
            $json = ConvertTo-Json -InputObject $JsonBody -Depth 30 -Compress
            $request.Content = [System.Net.Http.StringContent]::new($json, [Text.Encoding]::UTF8, 'application/json')
        }
        elseif ($PSBoundParameters.ContainsKey('Bytes')) {
            $request.Content = [System.Net.Http.ByteArrayContent]::new($Bytes)
            $request.Content.Headers.ContentType = [System.Net.Http.Headers.MediaTypeHeaderValue]::new('application/octet-stream')
        }

        $response = $script:HttpClient.SendAsync($request).GetAwaiter().GetResult()
        $status = [int]$response.StatusCode
        if ($status -notin $ExpectedStatus) {
            throw 'The HTTP endpoint returned an unexpected status.'
        }

        if ($BinaryResponse) {
            $body = $response.Content.ReadAsByteArrayAsync().GetAwaiter().GetResult()
        }
        else {
            $body = $response.Content.ReadAsStringAsync().GetAwaiter().GetResult()
        }

        $location = $null
        if ($response.Headers.Location) {
            $location = $response.Headers.Location.ToString()
        }

        return [ordered]@{
            status      = $status
            body        = $body
            location    = $location
            contentType = [string]$response.Content.Headers.ContentType
        }
    }
    finally {
        if ($response) { $response.Dispose() }
        $request.Dispose()
    }
}

function Invoke-Api {
    param(
        [Parameter(Mandatory = $true)][string]$Method,
        [Parameter(Mandatory = $true)][string]$Path,
        [string]$Token,
        [hashtable]$JsonBody,
        [byte[]]$Bytes
    )

    $requestArgs = @{
        Method = $Method
        Path   = $Path
    }
    if ($Token) { $requestArgs.Token = $Token }
    if ($PSBoundParameters.ContainsKey('JsonBody')) { $requestArgs.JsonBody = $JsonBody }
    if ($PSBoundParameters.ContainsKey('Bytes')) { $requestArgs.Bytes = $Bytes }

    $response = Invoke-Http @requestArgs
    try {
        $payload = ConvertFrom-Json -InputObject $response.body -AsHashtable
    }
    catch {
        throw 'The API returned a non-JSON response.'
    }

    if ($payload.code -ne 0) {
        throw 'The API returned a nonzero response code.'
    }

    return $payload
}

function New-TestAccount {
    param(
        [Parameter(Mandatory = $true)][string]$Label,
        [Parameter(Mandatory = $true)][string]$Email,
        [Parameter(Mandatory = $true)][string]$Password
    )

    $null = Invoke-Api -Method 'POST' -Path '/api/v4/user' -JsonBody @{
        email    = $Email
        password = $Password
        language = 'en-US'
    }
    Add-TestResult -Name "$Label registration" -Status 'passed' -Detail 'The API accepted a new account.'

    $login = Invoke-Api -Method 'POST' -Path '/api/v4/session/token' -JsonBody @{
        email    = $Email
        password = $Password
    }
    $accessToken = [string]$login.data.token.access_token
    if ([string]::IsNullOrWhiteSpace($accessToken)) {
        throw 'Login succeeded without an access token.'
    }
    Add-TestResult -Name "$Label login" -Status 'passed' -Detail 'The API issued an access token.'
    return $accessToken
}

function Upload-TestFile {
    param(
        [Parameter(Mandatory = $true)][string]$Token,
        [Parameter(Mandatory = $true)][string]$Uri,
        [Parameter(Mandatory = $true)][byte[]]$Content
    )

    $session = Invoke-Api -Method 'PUT' -Path '/api/v4/file/upload' -Token $Token -JsonBody @{
        uri           = $Uri
        size          = $Content.Length
        mime_type     = 'text/plain'
        last_modified = [DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds()
    }
    $sessionId = [string]$session.data.session_id
    if ([string]::IsNullOrWhiteSpace($sessionId)) {
        throw 'Upload session response did not include a session ID.'
    }

    $null = Invoke-Api -Method 'POST' -Path "/api/v4/file/upload/$sessionId/0" -Token $Token -Bytes $Content
}

function Get-AdminFileRows {
    param([Parameter(Mandatory = $true)][string]$Token, [string]$OwnerId)

    $conditions = @{}
    if ($OwnerId) { $conditions.file_user = $OwnerId }
    $response = Invoke-Api -Method 'POST' -Path '/api/v4/admin/file' -Token $Token -JsonBody @{
        page            = 1
        page_size       = 100
        conditions      = $conditions
        searches        = @{}
        order_by        = 'id'
        order_direction = 'asc'
    }
    return @($response.data.files)
}

try {
    New-Item -ItemType Directory -Path $runtimeDir -Force | Out-Null
    Copy-Item -LiteralPath $resolvedExe -Destination $runtimeExe
    New-Item -ItemType Directory -Path (Split-Path -Parent $databasePath) -Force | Out-Null

    $port = Get-FreeLoopbackPort
    $script:BaseUrl = "http://127.0.0.1:$port/"
    $sessionSecret = [Convert]::ToHexString([Security.Cryptography.RandomNumberGenerator]::GetBytes(48))
    $config = @"
[System]
Mode = master
Listen = 127.0.0.1:$port
Debug = false
SessionSecret = $sessionSecret

[Database]
Type = sqlite
DBFile = $databasePath
"@
    [IO.File]::WriteAllText($configPath, $config, [Text.UTF8Encoding]::new($false))

    $handler = [System.Net.Http.HttpClientHandler]::new()
    $handler.AllowAutoRedirect = $false
    $handler.UseProxy = $false
    $script:HttpClient = [System.Net.Http.HttpClient]::new($handler)
    $script:HttpClient.Timeout = [TimeSpan]::FromSeconds(20)

    $script:CurrentTest = 'Start isolated server'
    foreach ($item in Get-ChildItem Env:) {
        if ($item.Name.StartsWith('CR_CONF_', [StringComparison]::OrdinalIgnoreCase) -or
            $item.Name.StartsWith('CR_SETTING_', [StringComparison]::OrdinalIgnoreCase)) {
            $script:TemporaryOverrides[$item.Name] = $item.Value
            [Environment]::SetEnvironmentVariable($item.Name, $null, 'Process')
        }
    }
    [Environment]::SetEnvironmentVariable('CR_SETTING_siteURL', $script:BaseUrl.TrimEnd('/'), 'Process')
    [Environment]::SetEnvironmentVariable('CR_SETTING_register_enabled', '1', 'Process')
    [Environment]::SetEnvironmentVariable('CR_SETTING_email_active', '0', 'Process')
    [Environment]::SetEnvironmentVariable('CR_SETTING_reg_captcha', '0', 'Process')
    [Environment]::SetEnvironmentVariable('CR_SETTING_login_captcha', '0', 'Process')
    [Environment]::SetEnvironmentVariable('CR_SETTING_default_group', '2', 'Process')
    try {
        $script:ServerProcess = Start-Process -FilePath $runtimeExe `
            -ArgumentList @('server', '--use-working-dir', '--conf', ('"' + $configPath + '"')) `
            -WorkingDirectory $runtimeDir -PassThru -WindowStyle Hidden `
            -RedirectStandardOutput $stdoutPath -RedirectStandardError $stderrPath
    }
    finally {
        foreach ($item in Get-ChildItem Env:) {
            if ($item.Name.StartsWith('CR_CONF_', [StringComparison]::OrdinalIgnoreCase) -or
                $item.Name.StartsWith('CR_SETTING_', [StringComparison]::OrdinalIgnoreCase)) {
                [Environment]::SetEnvironmentVariable($item.Name, $null, 'Process')
            }
        }
        foreach ($name in $script:TemporaryOverrides.Keys) {
            [Environment]::SetEnvironmentVariable($name, $script:TemporaryOverrides[$name], 'Process')
        }
    }

    $script:CurrentTest = 'Server readiness ping'
    $deadline = [DateTimeOffset]::UtcNow.AddSeconds($StartupTimeoutSeconds)
    $ping = $null
    while ([DateTimeOffset]::UtcNow -lt $deadline) {
        $script:ServerProcess.Refresh()
        if ($script:ServerProcess.HasExited) {
            throw 'The isolated server exited before becoming ready.'
        }
        try {
            $ping = Invoke-Api -Method 'GET' -Path '/api/v4/site/ping'
            break
        }
        catch {
            Start-Sleep -Milliseconds 500
        }
    }
    if ($null -eq $ping) {
        throw 'The isolated server did not become ready before the timeout.'
    }
    $script:BackendVersion = [string]$ping.data
    if ([string]::IsNullOrWhiteSpace($script:BackendVersion) -or $script:BackendVersion.EndsWith('-pro')) {
        throw 'The ping endpoint did not report the expected free backend build.'
    }
    Add-TestResult -Name 'Backend readiness' -Status 'passed' -Detail 'The unauthenticated ping endpoint returned a free-build version.'

    $script:CurrentTest = 'Frontend asset serving'
    $versionResponse = Invoke-Http -Method 'GET' -Path '/version.json'
    $frontend = ConvertFrom-Json -InputObject $versionResponse.body -AsHashtable
    $script:FrontendVersion = [string]$frontend.version
    if ($frontend.name -ne 'cloudreve-frontend' -or $script:FrontendVersion -ne $script:BackendVersion) {
        throw 'The served frontend identity/version does not match the backend.'
    }

    $homePage = Invoke-Http -Method 'GET' -Path '/'
    if ($homePage.status -ne 200 -or $homePage.contentType -notmatch '^text/html' -or $homePage.body -notmatch '<html') {
        throw 'The root route did not serve the frontend document.'
    }
    $assetMatch = [Regex]::Match([string]$homePage.body, '(?i)src="(?<asset>[^" ]+\.js[^" ]*)"')
    if (-not $assetMatch.Success) {
        throw 'The frontend document did not reference a JavaScript bundle.'
    }
    $asset = Invoke-Http -Method 'GET' -Path $assetMatch.Groups['asset'].Value
    if ($asset.status -ne 200 -or $asset.body.Length -eq 0) {
        throw 'The frontend JavaScript bundle was not served.'
    }
    Add-TestResult -Name 'Frontend assets' -Status 'passed' -Detail 'The matching version manifest, homepage, and referenced JavaScript bundle were served.'

    $guid = [Guid]::NewGuid().ToString('N')
    $adminEmail = "smoke-admin-$guid@example.test"
    $memberEmail = "smoke-member-$guid@example.test"
    $adminPassword = [Convert]::ToHexString([Security.Cryptography.RandomNumberGenerator]::GetBytes(24)) + 'Aa1!'
    $memberPassword = [Convert]::ToHexString([Security.Cryptography.RandomNumberGenerator]::GetBytes(24)) + 'Bb2!'

    $script:CurrentTest = 'Register first user and verify administrator access'
    $adminToken = New-TestAccount -Label 'First user' -Email $adminEmail -Password $adminPassword
    $users = Invoke-Api -Method 'POST' -Path '/api/v4/admin/user' -Token $adminToken -JsonBody @{
        page = 1
        page_size = 100
        conditions = @{ user_email = $adminEmail }
        searches = @{}
    }
    $adminUserRows = @($users.data.users)
    if ($adminUserRows.Count -ne 1) {
        throw 'The first registered user could not access administrator user listing.'
    }
    Add-TestResult -Name 'First-user administrator role' -Status 'passed' -Detail 'The first registered account accessed the administrator user API.'

    $adminFileUri = "cloudreve://my/smoke-admin-$guid.txt"
    $adminBytes = [Text.Encoding]::UTF8.GetBytes("Cloudreve local API smoke test $guid`n")
    $script:CurrentTest = 'Upload and download a file as the first user'
    Upload-TestFile -Token $adminToken -Uri $adminFileUri -Content $adminBytes
    $download = Invoke-Api -Method 'POST' -Path '/api/v4/file/url' -Token $adminToken -JsonBody @{
        uris     = @($adminFileUri)
        download = $true
        no_cache = $true
    }
    $downloadUrl = [string]$download.data.urls[0].url
    if ([string]::IsNullOrWhiteSpace($downloadUrl)) {
        throw 'The uploaded file did not return a download URL.'
    }
    $downloaded = Invoke-Http -Method 'GET' -Path $downloadUrl -BinaryResponse
    $sha = [Security.Cryptography.SHA256]::Create()
    try {
        $expectedHash = [Convert]::ToHexString($sha.ComputeHash($adminBytes))
        $actualHash = [Convert]::ToHexString($sha.ComputeHash([byte[]]$downloaded.body))
    }
    finally {
        $sha.Dispose()
    }
    if ($expectedHash -ne $actualHash) {
        throw 'The downloaded file content did not match the uploaded bytes.'
    }
    Add-TestResult -Name 'Local upload and download' -Status 'passed' -Detail 'The local storage upload completed and the signed download returned identical bytes.'

    $script:CurrentTest = 'Create and read a public share'
    $createdShare = Invoke-Api -Method 'PUT' -Path '/api/v4/share' -Token $adminToken -JsonBody @{
        uri        = $adminFileUri
        is_private = $false
        downloads  = 0
        expire     = 0
        share_view = $false
    }
    $shareLink = [Uri]::new([Uri]$script:BaseUrl, [string]$createdShare.data)
    $shareId = $shareLink.AbsolutePath.TrimEnd('/').Split('/')[-1]
    if ([string]::IsNullOrWhiteSpace($shareId)) {
        throw 'The share creation response did not include a share ID.'
    }
    $publicShare = Invoke-Api -Method 'GET' -Path "/api/v4/share/info/$shareId"
    if (-not $publicShare.data.unlocked -or $publicShare.data.name -ne "smoke-admin-$guid.txt") {
        throw 'The anonymous share info endpoint did not return the shared file.'
    }
    $redirect = Invoke-Http -Method 'GET' -Path "/s/$shareId" -ExpectedStatus @(302)
    if (-not $redirect.location -or $redirect.location -notmatch '(^|/)home\?path=') {
        throw 'The public share short link did not redirect to the shared file view.'
    }
    Add-TestResult -Name 'Public share' -Status 'passed' -Detail 'Share creation, anonymous share metadata, and short-link redirect all succeeded.'

    $script:CurrentTest = 'Register a regular user and upload a second file'
    $memberToken = New-TestAccount -Label 'Regular user' -Email $memberEmail -Password $memberPassword
    $memberFileUri = "cloudreve://my/smoke-member-$guid.txt"
    $memberBytes = [Text.Encoding]::UTF8.GetBytes("Cloudreve member API smoke test $guid`n")
    Upload-TestFile -Token $memberToken -Uri $memberFileUri -Content $memberBytes
    Add-TestResult -Name 'Regular-user upload' -Status 'passed' -Detail 'A second, non-administrator account uploaded a local file.'

    $script:CurrentTest = 'Administrator file_user filtering'
    $allAdminFiles = Get-AdminFileRows -Token $adminToken
    $adminFileRow = @($allAdminFiles | Where-Object { $_.name -eq "smoke-admin-$guid.txt" }) | Select-Object -First 1
    $memberFileRow = @($allAdminFiles | Where-Object { $_.name -eq "smoke-member-$guid.txt" }) | Select-Object -First 1
    if ($null -eq $adminFileRow -or $null -eq $memberFileRow -or $adminFileRow.owner_id -eq $memberFileRow.owner_id) {
        throw 'The administrator file list did not contain both uploads with distinct owners.'
    }
    $adminOwned = Get-AdminFileRows -Token $adminToken -OwnerId ([string]$adminFileRow.owner_id)
    $memberOwned = Get-AdminFileRows -Token $adminToken -OwnerId ([string]$memberFileRow.owner_id)
    if (-not (@($adminOwned | Where-Object { $_.name -eq "smoke-admin-$guid.txt" }).Count -gt 0) -or
        @($adminOwned | Where-Object { $_.name -eq "smoke-member-$guid.txt" }).Count -gt 0 -or
        -not (@($memberOwned | Where-Object { $_.name -eq "smoke-member-$guid.txt" }).Count -gt 0) -or
        @($memberOwned | Where-Object { $_.name -eq "smoke-admin-$guid.txt" }).Count -gt 0) {
        throw 'The file_user condition did not isolate the user files.'
    }
    Add-TestResult -Name 'Administrator file_user filter' -Status 'passed' -Detail 'Filtering by each owner returned only that owners uploaded file.'
}
catch {
    $script:Failure = $script:CurrentTest
    $script:FailureDetail = $_.Exception.Message
    if ($script:FailureDetail.Length -gt 500) {
        $script:FailureDetail = $script:FailureDetail.Substring(0, 500)
    }
    Add-TestResult -Name $script:CurrentTest -Status 'failed' -Detail $script:FailureDetail
}
finally {
    if ($script:ServerProcess) {
        try {
            $script:ServerProcess.Refresh()
            if (-not $script:ServerProcess.HasExited) {
                $script:ServerProcess.Kill($true)
                if (-not $script:ServerProcess.WaitForExit(10000)) {
                    Stop-Process -Id $script:ServerProcess.Id -Force -ErrorAction SilentlyContinue
                    $null = $script:ServerProcess.WaitForExit(5000)
                }
            }
        }
        catch {
            Stop-Process -Id $script:ServerProcess.Id -Force -ErrorAction SilentlyContinue
        }
        $script:ServerProcess.Refresh()
        $script:ServerStopped = $script:ServerProcess.HasExited
        $script:ServerProcess.Dispose()
    }
    if ($script:HttpClient) { $script:HttpClient.Dispose() }

    $resolvedTempRoot = [IO.Path]::GetFullPath([IO.Path]::GetTempPath()).TrimEnd([IO.Path]::DirectorySeparatorChar) + [IO.Path]::DirectorySeparatorChar
    $resolvedTestRoot = [IO.Path]::GetFullPath($testRoot)
    $resolvedRuntimeDir = [IO.Path]::GetFullPath($runtimeDir)
    $runtimeParent = [IO.Path]::GetDirectoryName($resolvedRuntimeDir)
    if (-not $resolvedTestRoot.StartsWith($resolvedTempRoot, [StringComparison]::OrdinalIgnoreCase) -or
        -not [string]::Equals($runtimeParent, $resolvedTestRoot, [StringComparison]::OrdinalIgnoreCase)) {
        throw 'The temporary runtime path resolved outside its unique test directory.'
    }
    if ($script:ServerStopped -and (Test-Path -LiteralPath $resolvedRuntimeDir)) {
        Remove-Item -LiteralPath $resolvedRuntimeDir -Recurse -Force
    }

    if (-not $script:ServerStopped -and -not $script:Failure) {
        $script:Failure = 'Stop isolated server'
        Add-TestResult -Name $script:Failure -Status 'failed' -Detail 'The server process remained active after termination was requested.'
    }
    $failed = [bool]$script:Failure
    $resultValue = 'passed'
    if ($failed) { $resultValue = 'failed' }
    $completedAt = [DateTimeOffset]::UtcNow.ToString('o')
    $report = [ordered]@{
        schema_version      = 1
        suite               = 'Cloudreve isolated free-feature API smoke test'
        started_at_utc      = $startedAt.ToString('o')
        completed_at_utc    = $completedAt
        result              = $resultValue
        base_url            = $script:BaseUrl
        backend_version     = $script:BackendVersion
        frontend_version    = $script:FrontendVersion
        server_stopped      = $script:ServerStopped
        failed_test         = $script:Failure
        failure_detail      = $script:FailureDetail
        tests               = @($script:TestResults.ToArray())
    }
    $reportJson = ConvertTo-Json -InputObject $report -Depth 20
    [IO.File]::WriteAllText($reportPath, $reportJson, [Text.UTF8Encoding]::new($false))
}

Write-Output "Smoke report: $reportPath"
if ($script:Failure) {
    Write-Output "Smoke test failed at: $($script:Failure)"
    exit 1
}
Write-Output "Smoke test passed ($($script:TestResults.Count) checks)."
