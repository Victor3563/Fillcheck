# Download the official sample, or pass -Archive <file.zip> for offline setup.
param([string] $Archive)

$ErrorActionPreference = 'Stop'
$url = 'https://php.lobsterdata.com/info/sample/LOBSTER_SampleFile_AAPL_2012-06-21_10.zip'
$zipHash = '326839316D67D7819CA0541FFDF73CDB044D6AE4105CCE0EF9C615E8848E9D43'
$files = @{
    'AAPL_2012-06-21_34200000_57600000_message_10.csv'   = '6562394B996138D5C4527B1282E77A1A385E844110550C34628FBD73BC5411E5'
    'AAPL_2012-06-21_34200000_57600000_orderbook_10.csv' = 'ED75450031996E81BDC5FC985F6AFE6851C81D7B2B39BCCF13C56D845FE6FF5D'
}
$data = Join-Path (Split-Path -Parent $PSScriptRoot) 'data'
$missing = foreach ($name in $files.Keys) {
    $path = Join-Path $data $name
    if (-not (Test-Path -LiteralPath $path)) {
        $name
    } elseif ((Get-FileHash -LiteralPath $path -Algorithm SHA256).Hash -ne $files[$name]) {
        throw "Different file already exists at $path. Move it before preparing the sample."
    }
}
if (-not $missing) {
    Write-Output 'Both sample files already match their SHA-256 checksums.'
    return
}

Add-Type -AssemblyName System.IO.Compression.FileSystem
if ($Archive) {
    $stream = [System.IO.File]::OpenRead((Resolve-Path -LiteralPath $Archive).Path)
} else {
    Add-Type -AssemblyName System.Net.Http
    $client = [System.Net.Http.HttpClient]::new()
    try {
        $stream = [System.IO.MemoryStream]::new($client.GetByteArrayAsync($url).GetAwaiter().GetResult())
    } finally {
        $client.Dispose()
    }
}
try {
    if ((Get-FileHash -InputStream $stream -Algorithm SHA256).Hash -ne $zipHash) {
        throw 'Unexpected AAPL sample ZIP checksum. No data extracted.'
    }
    $stream.Position = 0
    $zip = [System.IO.Compression.ZipArchive]::new($stream)
    try {
        [System.IO.Directory]::CreateDirectory($data) | Out-Null
        foreach ($name in $missing) {
            $path = Join-Path $data $name
            [System.IO.Compression.ZipFileExtensions]::ExtractToFile($zip.GetEntry($name), $path, $false)
            if ((Get-FileHash -LiteralPath $path -Algorithm SHA256).Hash -ne $files[$name]) {
                throw "Unexpected SHA-256 for $path"
            }
            Write-Output "Verified $path"
        }
    } finally {
        $zip.Dispose()
    }
} finally {
    $stream.Dispose()
}
