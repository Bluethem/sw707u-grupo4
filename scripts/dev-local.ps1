<#
.SYNOPSIS
    Entorno local de FlowFacture en Windows SIN Docker: PostgreSQL, Redis,
    seed, API, worker y frontend, con un solo comando.

.DESCRIPTION
    - PostgreSQL: crea una instancia propia del proyecto en .devlocal\pgdata con
      los binarios de PostgreSQL ya instalados (16 o superior), escuchando solo
      en 127.0.0.1:55432. No toca el servicio PostgreSQL de la PC ni pide su
      contrasena.
    - Redis: servidor en memoria (scripts\devlocal\redis, miniredis). Si ya hay
      un Redis en el puerto, usa ese.
    - Backend: compila api, worker y seed en .devlocal\bin y los ejecuta en
      segundo plano (logs en .devlocal\logs).
    - Frontend: instala dependencias si faltan o si node_modules se instalo en
      Linux/Docker, y levanta `next dev`.

    Todo lo generado queda en .devlocal\ (ignorado por git).
    Para SUNAT beta, defina las variables SUNAT_* en la terminal antes de
    ejecutar `start` (ver .env.example); si no, se usa el SUNAT simulado.

.EXAMPLE
    .\scripts\dev-local.ps1 start            # levanta todo
.EXAMPLE
    .\scripts\dev-local.ps1 status           # muestra que esta corriendo
.EXAMPLE
    .\scripts\dev-local.ps1 test             # pruebas Go (unit + API + E2E) contra flowfacture_test
.EXAMPLE
    .\scripts\dev-local.ps1 stop             # detiene todo
.EXAMPLE
    .\scripts\dev-local.ps1 reset            # detiene y BORRA la base local y los blobs
#>
[CmdletBinding()]
param(
    [Parameter(Position = 0)]
    [ValidateSet('start', 'stop', 'status', 'test', 'reset')]
    [string]$Accion = 'start',
    [int]$PgPort = 55432,
    [int]$RedisPort = 6379,
    [int]$ApiPort = 8080,
    [int]$WebPort = 3000,
    [ValidateSet('accept', 'reject', 'error')]
    [string]$SunatFakeMode = 'accept',
    [switch]$SinFrontend
)

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version 2

$Root     = Split-Path -Parent $PSScriptRoot
$Dev      = Join-Path $Root '.devlocal'
$Bin      = Join-Path $Dev 'bin'
$Logs     = Join-Path $Dev 'logs'
$PgData   = Join-Path $Dev 'pgdata'
$Blobs    = Join-Path $Dev 'blobs'
$PidFile  = Join-Path $Dev 'pids.json'
$Backend  = Join-Path $Root 'src\backend'
$Frontend = Join-Path $Root 'src\frontend'
$RedisSrc = Join-Path $Root 'scripts\devlocal\redis'

# La carpeta puede pertenecer a otro usuario de Windows ("dubious ownership"):
# sin esto, go build falla al leer el estado de git.
$env:GOFLAGS = '-buildvcs=false'

$DbUser = 'ff'; $DbPass = 'ff'
$DbName = 'flowfacture'; $DbTest = 'flowfacture_test'

function Write-Paso([string]$m) { Write-Host "==> $m" -ForegroundColor Cyan }
function Write-Ok([string]$m)   { Write-Host "    $m" -ForegroundColor Green }
function Write-Aviso([string]$m){ Write-Host "    $m" -ForegroundColor Yellow }

# ---------------------------------------------------------------- requisitos
function Get-Requisito([string]$cmd, [string]$ayuda) {
    $c = Get-Command $cmd -ErrorAction SilentlyContinue
    if (-not $c) { throw "No se encontro '$cmd'. $ayuda" }
    return $c.Source
}

function Get-PgBin {
    $c = Get-Command initdb -ErrorAction SilentlyContinue
    if ($c) { return Split-Path -Parent $c.Source }
    $candidatos = Get-ChildItem 'C:\Program Files\PostgreSQL\*\bin\initdb.exe' -ErrorAction SilentlyContinue |
        Sort-Object { [int](Split-Path -Leaf (Split-Path -Parent (Split-Path -Parent $_.FullName))) } -Descending
    if ($candidatos) { return Split-Path -Parent $candidatos[0].FullName }
    throw "No se encontro PostgreSQL. Instale PostgreSQL 16 o superior (https://www.postgresql.org/download/windows/ o 'winget install PostgreSQL.PostgreSQL.16')."
}

function Test-Puerto([int]$port) {
    $tcp = New-Object System.Net.Sockets.TcpClient
    try {
        $iar = $tcp.BeginConnect('127.0.0.1', $port, $null, $null)
        if ($iar.AsyncWaitHandle.WaitOne(300) -and $tcp.Connected) { return $true }
        return $false
    } catch { return $false } finally { $tcp.Close() }
}

function Wait-Puerto([int]$port, [string]$nombre, [int]$segundos = 60) {
    $limite = (Get-Date).AddSeconds($segundos)
    while ((Get-Date) -lt $limite) {
        if (Test-Puerto $port) { return }
        Start-Sleep -Milliseconds 500
    }
    throw "$nombre no respondio en el puerto $port tras $segundos s. Revise $Logs."
}

# Ejecuta un programa nativo y falla si su codigo de salida no es 0.
function Invoke-Nativo([string]$exe, [string[]]$argumentos, [string]$que) {
    & $exe @argumentos
    if ($LASTEXITCODE -ne 0) { throw "$que fallo (codigo $LASTEXITCODE)." }
}

# Ejecuta una linea de cmd.exe desde un .cmd temporal: PowerShell 5.1 rompe
# las comillas anidadas al pasarlas a cmd /c (rutas con espacios).
function Invoke-Cmd([string]$linea) {
    $tmp = Join-Path $Dev ("run-" + [guid]::NewGuid().ToString('N') + '.cmd')
    Set-Content -Path $tmp -Value "@echo off`r`n$linea" -Encoding Default
    try { & cmd.exe /d /c "`"$tmp`"" } finally { Remove-Item $tmp -ErrorAction SilentlyContinue }
}

# ---------------------------------------------------------------- procesos
function Get-Pids {
    if (Test-Path $PidFile) {
        $obj = Get-Content $PidFile -Raw | ConvertFrom-Json
        $h = @{}
        foreach ($p in $obj.PSObject.Properties) { $h[$p.Name] = [int]$p.Value }
        return $h
    }
    return @{}
}

function Save-Pids($pids) {
    New-Item -ItemType Directory -Force $Dev | Out-Null
    ($pids | ConvertTo-Json) | Set-Content -Encoding UTF8 $PidFile
}

# Nombre de proceso esperado por servicio. Windows reutiliza los PID: tras un
# reinicio, el PID guardado puede ser de otro programa (p. ej. un postgres del
# sistema). Sin comprobar el nombre, 'start' se negaba a arrancar y 'stop'
# podia matar un proceso ajeno.
$ProcesoEsperado = @{ redis = 'devredis'; api = 'api'; worker = 'worker'; web = 'node' }

function Test-Proceso([int]$procId, [string]$servicio = '') {
    $p = Get-Process -Id $procId -ErrorAction SilentlyContinue
    if (-not $p) { return $false }
    if ($servicio -and $ProcesoEsperado.ContainsKey($servicio)) {
        return $p.ProcessName -ieq $ProcesoEsperado[$servicio]
    }
    return $true
}

function Start-Servicio([string]$nombre, [string]$exe, [string[]]$argumentos, [string]$dir) {
    $out = Join-Path $Logs "$nombre.log"
    $err = Join-Path $Logs "$nombre.err.log"
    $opts = @{
        FilePath = $exe; WorkingDirectory = $dir; PassThru = $true; WindowStyle = 'Hidden'
        RedirectStandardOutput = $out; RedirectStandardError = $err
    }
    # Start-Process rechaza un -ArgumentList vacio.
    if ($argumentos -and $argumentos.Count -gt 0) { $opts['ArgumentList'] = $argumentos }
    $p = Start-Process @opts
    return $p.Id
}

# ---------------------------------------------------------------- entorno
function Set-EnvBackend([string]$db, [int]$redisDb) {
    $env:DATABASE_URL        = "postgres://${DbUser}:${DbPass}@127.0.0.1:${PgPort}/${db}?sslmode=disable"
    $env:REDIS_URL           = "redis://127.0.0.1:${RedisPort}/${redisDb}"
    $env:HTTP_ADDR           = ":$ApiPort"
    $env:CORS_ORIGINS        = "http://localhost:$WebPort,http://127.0.0.1:$WebPort"
    $env:MIGRATE_ON_START    = 'true'
    $env:BLOB_DIR            = $Blobs
    $env:FRONTEND_PUBLIC_URL = "http://localhost:$WebPort"
    $env:SUNAT_FAKE_MODE     = $SunatFakeMode
    if (-not $env:SECRETS_MASTER_KEY) { $env:SECRETS_MASTER_KEY = 'ZGV2bG9jYWwtMDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY=' }
}

# ---------------------------------------------------------------- postgres
function Start-Postgres {
    $pg = Get-PgBin
    Write-Paso "PostgreSQL ($pg) en 127.0.0.1:$PgPort"
    if (-not (Test-Path (Join-Path $PgData 'PG_VERSION'))) {
        New-Item -ItemType Directory -Force $Dev | Out-Null
        # trust solo es aceptable porque escucha unicamente en 127.0.0.1.
        Invoke-Nativo (Join-Path $pg 'initdb.exe') @('-D', $PgData, '-U', 'postgres', '-A', 'trust', '-E', 'UTF8', '--locale=C') 'initdb' | Out-Null
        Write-Ok 'instancia creada en .devlocal\pgdata'
    }
    if (-not (Test-Puerto $PgPort)) {
        # postgres hereda la salida de pg_ctl: si fuera un pipe de PowerShell, la
        # llamada no terminaria nunca. Por eso se redirige a un archivo via cmd.
        $pgctl = Join-Path $pg 'pg_ctl.exe'
        $pglog = Join-Path $Logs 'postgres.log'
        $ctlLog = Join-Path $Logs 'pg_ctl.log'
        Invoke-Cmd "`"$pgctl`" -D `"$PgData`" -o `"-p $PgPort -c listen_addresses=127.0.0.1`" -l `"$pglog`" -w start > `"$ctlLog`" 2>&1"
        if ($LASTEXITCODE -ne 0) { throw "pg_ctl start fallo (codigo $LASTEXITCODE). Revise $ctlLog y $pglog." }
    }
    $psql = Join-Path $pg 'psql.exe'
    $base = @('-h', '127.0.0.1', '-p', "$PgPort", '-U', 'postgres', '-d', 'postgres', '-Atq', '-c')
    if (-not (& $psql @base "SELECT 1 FROM pg_roles WHERE rolname='$DbUser'")) {
        Invoke-Nativo $psql ($base + "CREATE ROLE $DbUser LOGIN PASSWORD '$DbPass' CREATEDB") 'crear rol'
    }
    foreach ($db in @($DbName, $DbTest)) {
        if (-not (& $psql @base "SELECT 1 FROM pg_database WHERE datname='$db'")) {
            Invoke-Nativo $psql ($base + "CREATE DATABASE $db OWNER $DbUser") "crear base $db"
        }
    }
    Write-Ok "bases '$DbName' y '$DbTest' listas (usuario $DbUser/$DbPass)"
}

function Stop-Postgres {
    if (Test-Path (Join-Path $PgData 'postmaster.pid')) {
        $pg = Get-PgBin
        Invoke-Cmd "`"$(Join-Path $pg 'pg_ctl.exe')`" -D `"$PgData`" -m fast stop > nul 2>&1"
        Write-Ok 'PostgreSQL detenido'
    }
}

# ---------------------------------------------------------------- redis
function Start-Redis($pids) {
    Write-Paso "Redis en 127.0.0.1:$RedisPort"
    if (Test-Puerto $RedisPort) {
        Write-Aviso "ya hay algo escuchando en $RedisPort; se usara ese Redis"
        return
    }
    $exe = Join-Path $Bin 'devredis.exe'
    Push-Location $RedisSrc
    try { Invoke-Nativo 'go' @('build', '-o', $exe, '.') 'compilar devredis' } finally { Pop-Location }
    $pids['redis'] = Start-Servicio 'redis' $exe @('-addr', "127.0.0.1:$RedisPort") $Dev
    Wait-Puerto $RedisPort 'Redis' 20
    Write-Ok 'Redis en memoria listo (las sesiones se pierden al detenerlo)'
}

# ---------------------------------------------------------------- backend
function Build-Backend {
    Write-Paso 'Compilando backend (api, worker, seed)'
    Push-Location $Backend
    try {
        foreach ($c in @('api', 'worker', 'seed')) {
            Invoke-Nativo 'go' @('build', '-o', (Join-Path $Bin "$c.exe"), "./cmd/$c") "compilar $c"
        }
    } finally { Pop-Location }
    Write-Ok 'binarios en .devlocal\bin'
}

# ---------------------------------------------------------------- frontend
function Invoke-Pnpm([string[]]$argumentos) {
    $pkg = Get-Content (Join-Path $Frontend 'package.json') -Raw | ConvertFrom-Json
    $version = 'pnpm'
    if ($pkg.PSObject.Properties['packageManager']) { $version = $pkg.packageManager }
    # npx usa exactamente la version fijada en package.json, aunque el pnpm global falle.
    Invoke-Nativo 'npx' (@('--yes', $version) + $argumentos) "pnpm $($argumentos -join ' ')"
}

function Test-NodeModulesWindows {
    $nm = Join-Path $Frontend 'node_modules'
    if (-not (Test-Path (Join-Path $nm 'next\dist\bin\next'))) { return $false }
    # Instalado dentro de Docker/Linux: trae el compilador SWC de Linux y no el de Windows.
    $swcWin = Get-ChildItem (Join-Path $nm '.pnpm') -Filter '@next+swc-win32*' -ErrorAction SilentlyContinue
    return [bool]$swcWin
}

function Install-Frontend {
    Write-Paso 'Dependencias del frontend'
    if (Test-NodeModulesWindows) { Write-Ok 'node_modules valido para Windows'; return }
    $nm = Join-Path $Frontend 'node_modules'
    if (Test-Path $nm) {
        Write-Aviso 'node_modules no sirve en Windows (instalado en Linux/Docker); se reinstala'
        # rmdir no sigue las junctions de pnpm (Remove-Item -Recurse podria hacerlo).
        cmd /c rmdir /s /q "`"$nm`""
    }
    Push-Location $Frontend
    try { Invoke-Pnpm @('install', '--frozen-lockfile') } finally { Pop-Location }
}

function Start-Frontend($pids) {
    Write-Paso "Frontend en http://localhost:$WebPort"
    $env:NEXT_PUBLIC_API_URL = "http://localhost:$ApiPort"
    $env:NEXT_TELEMETRY_DISABLED = '1'
    $node = Get-Requisito 'node' 'Instale Node.js 20 o superior (winget install OpenJS.NodeJS.LTS).'
    $pids['web'] = Start-Servicio 'web' $node @('node_modules\next\dist\bin\next', 'dev', '-p', "$WebPort") $Frontend
    Wait-Puerto $WebPort 'Frontend' 90
    Write-Ok 'Next.js listo (la primera carga de cada pantalla compila y tarda unos segundos)'
}

# ---------------------------------------------------------------- acciones
function Invoke-Start {
    Get-Requisito 'go' 'Instale Go 1.26 o superior (winget install GoLang.Go).' | Out-Null
    if (-not $SinFrontend) { Get-Requisito 'node' 'Instale Node.js 20 o superior (winget install OpenJS.NodeJS.LTS).' | Out-Null }
    New-Item -ItemType Directory -Force $Bin, $Logs, $Blobs | Out-Null

    $pids = Get-Pids
    foreach ($n in @('api', 'worker', 'web')) {
        if ($pids.ContainsKey($n) -and (Test-Proceso $pids[$n] $n)) {
            throw "El servicio '$n' ya esta corriendo (PID $($pids[$n])). Ejecute 'stop' primero."
        }
    }
    foreach ($port in @($ApiPort) + $(if ($SinFrontend) { @() } else { @($WebPort) })) {
        if (Test-Puerto $port) { throw "El puerto $port ya esta en uso. Cierre ese proceso o use -ApiPort / -WebPort." }
    }

    Start-Postgres
    Start-Redis $pids
    Save-Pids $pids
    Build-Backend
    Set-EnvBackend $DbName 0

    Write-Paso 'Migraciones y datos demo (seed)'
    Invoke-Nativo (Join-Path $Bin 'seed.exe') @() 'seed'

    Write-Paso "API en http://localhost:$ApiPort"
    $pids['api'] = Start-Servicio 'api' (Join-Path $Bin 'api.exe') @() $Backend
    Save-Pids $pids
    Wait-Puerto $ApiPort 'API' 30
    Write-Ok "health: $((Invoke-WebRequest -UseBasicParsing "http://127.0.0.1:$ApiPort/health").Content)"

    Write-Paso "Worker (SUNAT_FAKE_MODE=$SunatFakeMode)"
    $pids['worker'] = Start-Servicio 'worker' (Join-Path $Bin 'worker.exe') @() $Backend
    Save-Pids $pids
    Start-Sleep -Seconds 2
    if (-not (Test-Proceso $pids['worker'] 'worker')) { throw "El worker se detuvo. Revise $Logs\worker.err.log" }
    Write-Ok 'worker corriendo'

    if (-not $SinFrontend) {
        Install-Frontend
        Start-Frontend $pids
        Save-Pids $pids
    }

    Write-Host ''
    Write-Host 'FlowFacture local listo:' -ForegroundColor Green
    Write-Host "  Web:    http://localhost:$WebPort"
    Write-Host "  API:    http://localhost:$ApiPort/health"
    Write-Host '  Admin:  admin@flowfacture.local  / Admin123!'
    Write-Host '  Cajero: cajero@flowfacture.local / Cajero123!'
    Write-Host "  Logs:   $Logs"
    Write-Host '  Detener: .\scripts\dev-local.ps1 stop'
}

function Invoke-Stop {
    Write-Paso 'Deteniendo servicios'
    $pids = Get-Pids
    foreach ($n in @('web', 'worker', 'api', 'redis')) {
        if ($pids.ContainsKey($n) -and (Test-Proceso $pids[$n] $n)) {
            # /T: next dev lanza procesos hijos.
            cmd /c "taskkill /PID $($pids[$n]) /T /F >nul 2>&1"
            Write-Ok "$n detenido (PID $($pids[$n]))"
        }
    }
    if (Test-Path $PidFile) { Remove-Item $PidFile }
    Stop-Postgres
}

function Invoke-Status {
    $pids = Get-Pids
    $filas = @(
        @{ n = 'postgres'; puerto = $PgPort },
        @{ n = 'redis';    puerto = $RedisPort },
        @{ n = 'api';      puerto = $ApiPort },
        @{ n = 'worker';   puerto = $null },
        @{ n = 'web';      puerto = $WebPort }
    )
    foreach ($f in $filas) {
        $estado = 'detenido'
        if ($f.puerto -and (Test-Puerto $f.puerto)) { $estado = "escuchando en $($f.puerto)" }
        elseif ($pids.ContainsKey($f.n) -and (Test-Proceso $pids[$f.n] $f.n)) { $estado = "corriendo (PID $($pids[$f.n]))" }
        '{0,-9} {1}' -f $f.n, $estado
    }
}

function Invoke-Test {
    Get-Requisito 'go' 'Instale Go 1.26 o superior (winget install GoLang.Go).' | Out-Null
    New-Item -ItemType Directory -Force $Bin, $Logs, $Blobs | Out-Null
    $pids = Get-Pids
    Start-Postgres
    Start-Redis $pids
    Save-Pids $pids
    # Las pruebas TRUNCAN tablas: siempre flowfacture_test y Redis DB 1, nunca la base de desarrollo.
    Set-EnvBackend $DbTest 1
    Push-Location $Backend
    try {
        Write-Paso 'Esquema de la base de pruebas'
        Invoke-Nativo 'go' @('run', './cmd/seed') 'seed de pruebas'
        Write-Paso 'go test ./... (unitarias + integracion + API + E2E)'
        Invoke-Nativo 'go' @('test', '-count=1', '-p', '1', './...') 'go test'
    } finally { Pop-Location }
    Write-Host 'Todas las pruebas pasaron.' -ForegroundColor Green
}

switch ($Accion) {
    'start'  { Invoke-Start }
    'stop'   { Invoke-Stop }
    'status' { Invoke-Status }
    'test'   { Invoke-Test }
    'reset'  {
        Invoke-Stop
        foreach ($d in @($PgData, $Blobs)) { if (Test-Path $d) { Remove-Item -Recurse -Force $d } }
        Write-Ok 'base local y blobs borrados; ejecute start para recrearlos'
    }
}
