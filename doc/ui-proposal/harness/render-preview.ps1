# Generate standalone preview pages from the real master templates.
# It renders master/views/page/index.html + __head/__navbar/__sidebar with mock
# data, so the preview uses the exact production markup and CSS.
# Verification helper only - not part of the runtime.
$Root = (Resolve-Path (Join-Path $PSScriptRoot "..\..\..")).Path
$master = Join-Path $Root "master"
$out = $PSScriptRoot
$staticUrl = "file:///" + ($master.Replace('\', '/')) + "/static"

function Read-Utf8([string]$p) { [System.IO.File]::ReadAllText($p, [System.Text.Encoding]::UTF8) }

$headTpl = @"
<head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <title>Commander UI preview</title>
    <link href="$staticUrl/css/bootstrap.min.css" rel="stylesheet">
    <link href="$staticUrl/css/commander.css" rel="stylesheet">
    <script src="$staticUrl/js/vue.min.js"></script>
</head>
"@

$jsTpl = @"
<script src="$staticUrl/js/jquery.min.js"></script>
<script src="$staticUrl/js/bootstrap.min.js"></script>
"@

# ---------- home ----------
$html = Read-Utf8 (Join-Path $master "views\page\index.html")
$html = $html.Replace('{[template "__head.html"]}', $headTpl)
$html = $html.Replace('{[template "__navbar.html"]}', (Read-Utf8 (Join-Path $master "views\public\__navbar.html")))
$html = $html.Replace('{[template "__sidebar.html" .]}', (Read-Utf8 (Join-Path $master "views\public\__sidebar.html")))
$html = $html.Replace('{[template "__js.html"]}', $jsTpl)
$html = $html.Replace('{[template "__init_js.html"]}', "")

# Go template conditionals - mock data has alarm = 3, so the "has alarm" branch wins.
$html = $html.Replace('{[if ne .alarm 0]} is-alarm{[end]}', ' is-alarm')
$html = [regex]::Replace($html, '\{\[if ne \.alarm 0\]\}\s*(<span class="kpi-chip bad">[\s\S]*?</span>)\s*\{\[else\]\}\s*<span class="kpi-chip ok">[\s\S]*?</span>\s*\{\[end\]\}', '$1')
$html = [regex]::Replace($html, '\{\[if ne \.alarm 0\]\}([\s\S]*?)\{\[end\]\}', '$1')

# Sidebar active state: nav = home
$html = $html.Replace('{[if eq .nav "home"]}class="active"{[end]}', 'class="active"')
$html = [regex]::Replace($html, '\{\[if eq \.nav "[a-z_]+"\]\}class="active"\{\[end\]\}', '')

# Scalar placeholders
$vals = @{ slave_online = "3"; slave_total = "4"; project = "12"; alarm = "3"; gateway = "7" }
foreach ($k in $vals.Keys) { $html = $html.Replace("{[.$k]}", $vals[$k]) }

# Replace the real page script (it depends on commander.js and the backend API).
$mockVue = @"
<script>
    var mockServers = [
        { ip: "192.168.0.190", host_name: "master1", online: "在线", sys_type: "linux / amd64", slave_version: "v1.2.0", has_docker: "true", docker_version: "20.10.11", now_cpu_rate: "9", now_mem_rate: "12", cpu_core_number: "8", mem_totle: "15872", disk_totle: "136996" },
        { ip: "192.168.0.191", host_name: "node1", online: "在线", sys_type: "linux / amd64", slave_version: "v1.2.0", has_docker: "true", docker_version: "20.10.11", now_cpu_rate: "47", now_mem_rate: "63", cpu_core_number: "4", mem_totle: "7936", disk_totle: "52428" },
        { ip: "192.168.0.192", host_name: "node2", online: "离线", sys_type: "linux / amd64", slave_version: "v1.1.8", has_docker: "false", docker_version: "", now_cpu_rate: "0", now_mem_rate: "0", cpu_core_number: "2", mem_totle: "3968", disk_totle: "25600" },
        { ip: "192.168.0.193", host_name: "win-node3", online: "在线", sys_type: "windows / amd64", slave_version: "v1.2.0", has_docker: "true", docker_version: "24.0", now_cpu_rate: "22", now_mem_rate: "38", cpu_core_number: "6", mem_totle: "12288", disk_totle: "102400" }
    ];
    var app = new Vue({
        el: '#app',
        data: { slve_info: mockServers, now_slave: {} },
        methods: {
            GetSlveInfo: function () {},
            GoToSlave: function (item, event) { if (event && event.target && event.target.closest && event.target.closest('a, button')) { return; } console.log('goto slave', item && item.ip); },
            SlaveInfo: function (item) { this.now_slave = item; },
            DeleteSlave: function () {},
            OpenSSH: function () {},
            OpenWs2SSH: function () {}
        }
    });
</script>
"@
$rxScript = [regex]'<script>[\s\S]*?var app = new Vue[\s\S]*?</script>'
$html = $rxScript.Replace($html, $mockVue, 1)
[System.IO.File]::WriteAllText((Join-Path $out "home.html"), $html, (New-Object System.Text.UTF8Encoding($false)))

# ---------- login ----------
$login = Read-Utf8 (Join-Path $master "views\page\login.html")
$login = $login.Replace('{[template "__head.html"]}', $headTpl)
[System.IO.File]::WriteAllText((Join-Path $out "login.html"), $login, (New-Object System.Text.UTF8Encoding($false)))

Write-Output "preview generated:"
Get-ChildItem $out -Filter *.html | Select-Object Name, Length | Format-Table -AutoSize | Out-String | Write-Output
