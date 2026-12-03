param([Alias('skip-ingest')][switch]$SkipIngest, [int]$TimeoutSec=180)
$ErrorActionPreference='Stop'
if ($PSVersionTable.PSVersion.Major -lt 7) { throw '冒烟上传需要 PowerShell 7 或更高版本' }
$root = Split-Path $PSScriptRoot
$cfg = @{}
foreach ($line in [IO.File]::ReadAllLines((Join-Path $root '.env.lite'))) {
    if ($line -match '^([A-Z_0-9]+)=(.*)$') { $cfg[$Matches[1]]=$Matches[2] }
}
function Setting($key,$fallback) {
    $v=[Environment]::GetEnvironmentVariable($key)
    if ($v) {return $v}; if ($cfg[$key]) {return $cfg[$key]}; return $fallback
}
$rag="http://127.0.0.1:$(Setting LITE_RAG_PORT 8899)"
$mcp="http://127.0.0.1:$(Setting LITE_MCP_PORT 8898)"
$admin="http://127.0.0.1:$(Setting LITE_ADMIN_PORT 3003)"
$headers=@{}
function Api($method,$route,$body=$null,$form=$null) {
    $opts=@{Method=$method;Uri="$rag$route";Headers=$headers;TimeoutSec=15}
    if ($null -ne $body) {$opts.Body=($body|ConvertTo-Json -Depth 8 -Compress);$opts.ContentType='application/json; charset=utf-8'}
    if ($form) {$opts.Form=$form}
    $r=Invoke-RestMethod @opts
    if ($r.code -ne 200) {throw "接口 $route 返回业务码 $($r.code)"}
    return $r.data
}
$rows=[ordered]@{'健康'='未执行';'认证'='未执行';'入库'='未执行';'溯源'='未执行';'MCP'='未执行'}
$step='健康'
try {
    $deadline=[datetime]::UtcNow.AddSeconds($TimeoutSec)
    foreach ($url in @("$rag/healthz","$mcp/healthz",$admin)) {
        while ($true) {
            try {$null=Invoke-WebRequest $url -TimeoutSec 3; break} catch {
                if ([datetime]::UtcNow -ge $deadline) {throw "等待 $url 超时"}
                Write-Output "等待 $url";Start-Sleep -Seconds 2
            }
        }
    }
    $rows[$step]='PASS';$step='认证'
    $login=Api Post /v1/auth/login @{email=(Setting BOOTSTRAP_ADMIN_EMAIL '');password=(Setting BOOTSTRAP_ADMIN_PASSWORD '')}
    if (!$login.access_token) {throw '登录未返回令牌'}
    $headers.Authorization="Bearer $($login.access_token)"
    $null=Api Get /v1/auth/me
    $rows[$step]='PASS'
    if ($SkipIngest) { $rows['入库']='SKIP';$rows['溯源']='SKIP' }
    else {
        $step='入库'
        $name='RAGDeck-Lite-Smoke'
        $page=1
        do {
            $list=Api Get "/api/admin/kb/bases?page=$page&page_size=100"
            $kb=$list.items|Where-Object name -eq $name|Select-Object -First 1
            $page++
        } while (!$kb -and ($page-1)*100 -lt $list.total)
        if (!$kb) {$kb=Api Post /api/admin/kb/bases @{name=$name}}
        $file=Get-Item -LiteralPath (Join-Path $root 'backend/scripts/evaluation/s44_public_corpus/docs/入驻与签收.md')
        $receipt=Api Post /api/admin/kb/documents/upload $null @{kb_id=[string]$kb.id;file=$file}
        if (!$receipt.document_id) {throw '上传缺少文档回执'}
        $deadline=[datetime]::UtcNow.AddSeconds($TimeoutSec)
        do {
            $list=Api Get "/api/admin/kb/documents?kb_id=$($kb.id)&page_size=100"
            $doc=$list.items |Where-Object id -eq $receipt.document_id|Select-Object -First 1
            if ($doc.status -eq 'completed') {break}
            if ($doc.status -eq 'failed') {throw "文档 $($doc.id) 入库失败"}
            if ([datetime]::UtcNow -ge $deadline) {throw '文档入库超时'}
            Start-Sleep -Seconds 2
        } while ($true)
        $rows[$step]='PASS';$step='溯源'
        # 健康探针恢复后，Milvus 仍可能正在加载封存段；仅重试只读检索的临时 HTTP 错误。
        $until=[datetime]::UtcNow.AddSeconds([math]::Min(20,$TimeoutSec))
        while ($true) {
            try {
                $hits=Api Post /api/admin/kb/retrieve @{kb_ids=@($kb.id);query='签收凭单 RC-17 要保留多久？';top_k=5;strategy_profile='deep_study';retrieval_mode='fast';enable_tree_navigation=$false}
                break
            } catch {
                if ([int]$_.Exception.Response.StatusCode -notin 500,502,503,504 -or [datetime]::UtcNow -ge $until) {throw}
                Write-Output '等待检索服务加载集合'
                Start-Sleep -Seconds 2
            }
        }
        if (!($hits.items|Where-Object {$_.content -and $_.citation.chunk_id -and $_.citation.document_id -eq $doc.id -and $_.citation.kb_id -eq $kb.id})) {throw '缺少已上传文档的命中与引用'}
        $rows[$step]='PASS'
    }
    $step='MCP'
    $headers.Accept='application/json, text/event-stream'
    function Rpc($id,$method,$params) {
        $msg=@{jsonrpc='2.0';method=$method;params=$params}
        if ($id) {$msg.id=$id}
        $r=Invoke-RestMethod "$mcp/mcp" -Method Post -Headers $headers -ContentType 'application/json' -Body ($msg|ConvertTo-Json -Depth 8 -Compress) -TimeoutSec 10
        if ($id -and ($r.error -or $r.id -ne $id -or !$r.result)) {throw "MCP $method 失败"}
        return $r.result
    }
    $hello=Rpc 1 initialize @{protocolVersion='2025-06-18';capabilities=@{};clientInfo=@{name='lite-smoke';version='1'}}
    if (!$hello.protocolVersion) {throw '缺少 MCP 协商版本'}
    $headers['MCP-Protocol-Version']=$hello.protocolVersion
    $null=Rpc $null 'notifications/initialized' @{}
    $catalog=Rpc 2 'tools/list' @{}
    foreach ($tool in 'list_knowledge_bases','retrieve_knowledge','get_document_outline','read_chunk_context','ingest_note_or_url') {
        if ($tool -notin $catalog.tools.name) {throw "缺少工具 $tool"}
    }
    $rows[$step]='PASS'
} catch {
    $rows[$step]='FAIL'
    [Console]::Error.WriteLine("步骤 $step 失败：$($_.Exception.Message)")
} finally {
    foreach ($k in $rows.Keys) {Write-Output "[$($rows[$k])] $k"}
}
if ('FAIL' -in $rows.Values) {exit 1}
