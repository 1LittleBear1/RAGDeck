param([Alias('dry-run')][switch]$DryRun,[string]$Config='config.yaml',[string]$Output='runtime/s44/report',[string]$MappedDataset,[string]$ImportUrl,[string]$EnvFile)
$ErrorActionPreference='Stop'
$root=Split-Path $PSScriptRoot
if (!$EnvFile) {$EnvFile=Join-Path $root '.env.lite'}
Push-Location (Join-Path $root backend)
$saved=@{}
function Set-LocalEnv($k,$v) {
    if (!$saved.ContainsKey($k)) {$saved[$k]=[Environment]::GetEnvironmentVariable($k)}
    [Environment]::SetEnvironmentVariable($k,$v)
}
function Run-Go([string[]]$argv) { & go @argv; if ($LASTEXITCODE) {throw "Go 命令未通过（退出码 $LASTEXITCODE）"} }
try {
    $dir='scripts/evaluation/s44_public_corpus'
    $check=@('run','./cmd/eval-dataset-check','-corpus-dir',$dir,'-dataset',"$dir/dataset_s44_public_50.json")
    Run-Go $check
    if ($DryRun) {
        Run-Go @('test','-count=1','./cmd/retrieval-eval','-run','^TestS44PublicCorpusAndReports$')
        Write-Output '校验完成。未访问模型或写入知识库。';return
    }
    if (Test-Path -LiteralPath $EnvFile) {
        foreach ($line in [IO.File]::ReadAllLines((Resolve-Path $EnvFile))) {
            if ($line -match '^([A-Z_0-9]+)=(.*)$' -and ![Environment]::GetEnvironmentVariable($Matches[1])) {Set-LocalEnv $Matches[1] $Matches[2]}
        }
    }
    $defaults=@{DB_USER='root';DB_NAME='ragdeck';DB_HOST='127.0.0.1';DB_PORT=($env:LITE_MYSQL_PORT ?? '3308');MILVUS_ADDRESS=('127.0.0.1:'+($env:LITE_MILVUS_PORT ?? '19531'))}
    foreach ($k in $defaults.Keys) {if (![Environment]::GetEnvironmentVariable($k)){Set-LocalEnv $k $defaults[$k]}}
    $parent=Split-Path $Output -Parent;if($parent){New-Item -ItemType Directory -Force $parent|Out-Null}
    if (!$MappedDataset) {
        if (!$ImportUrl) {$ImportUrl='http://127.0.0.1:'+($env:LITE_RAG_PORT ?? '8899')}
        foreach ($i in 1..3) {foreach ($key in 'TENANT_ID','KB_ID','API_KEY','COLLECTION'){
            $v=[Environment]::GetEnvironmentVariable("S44_${i}_$key")
            if (!$v) {throw "请配置 S44_${i}_$key 或指定 -MappedDataset（见语料 README）"}
            Set-LocalEnv "S24_${i}_$key" $v
        }}
        $MappedDataset="$Output.mapped.json"
        Run-Go ($check+@('-import-demo',$ImportUrl,'-mapped',$MappedDataset,'-config',$Config))
    }
    Run-Go @('run','./cmd/retrieval-eval','-s44','-dataset',$MappedDataset,'-config',$Config,'-output',$Output)
} finally {
    foreach ($k in $saved.Keys) {[Environment]::SetEnvironmentVariable($k,$saved[$k])}
    Pop-Location
}
