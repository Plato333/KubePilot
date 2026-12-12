param(
    [Parameter(Mandatory)]
    [string] $Kubeconfig,
    [int] $HttpPort = 18080,
    [int] $ProbePort = 18081
)

$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$Kubeconfig = (Resolve-Path $Kubeconfig).Path
$system = 'kubepilot-system'
$manager = 'deployment/kubepilot-controller-manager'
$namespace = 'kubepilot-e2e-' + (Get-Random -Maximum 1000000)
$name = 'acceptance-app'
$selector = "app.kubernetes.io/instance=$name"
$appsPath = "/api/v1/namespaces/$namespace/apps"
$appPath = "$appsPath/$name"

function K { & kubectl --kubeconfig $Kubeconfig @args }
function Resource { K -n $namespace @args }
function Get-Object { Resource get @args -o json | ConvertFrom-Json }
function Assert($condition, $message) { if (!$condition) { throw $message } }

function Wait-For($description, [scriptblock] $check) {
    $deadline = (Get-Date).AddSeconds(120)
    do {
        $result = & $check
        if ($result) { return $result }
        Start-Sleep -Milliseconds 200
    } while ((Get-Date) -lt $deadline)
    throw "Timed out waiting for $description"
}

function Api($method, $path, $status = 200, $body = $null) {
    $options = @{
        Uri = "http://127.0.0.1:$HttpPort$path"
        Method = $method
        SkipHttpErrorCheck = $true
        TimeoutSec = 10
    }
    if ($null -ne $body) {
        $options.ContentType = 'application/json'
        $options.Body = $body | ConvertTo-Json -Depth 10 -Compress
    }
    $response = Invoke-WebRequest @options
    Assert ($response.StatusCode -eq $status) "$method $path returned $($response.StatusCode) $($response.Content)"
    $payload = $response.Content | ConvertFrom-Json
    if ($status -lt 400) { Assert ($payload.code -eq 0) "$method $path returned $($response.Content)" }
    return $payload.data
}

function New-TestApp {
    Api POST $appsPath 202 @{
        name = $name
        image = 'nginx:1.28-alpine'
        replicas = 2
        port = 80
        env = @(@{name = 'ACCEPTANCE'; value = 'true'})
        resources = @{
            requests = @{cpu = '10m'; memory = '8Mi'}
            limits = @{cpu = '100m'; memory = '32Mi'}
        }
    }
}

function Wait-ForApp($replicas, $ready, $phase) {
    Wait-For "App $phase ($ready/$replicas)" {
        $app = Api GET $appPath
        if ($app.replicas -eq $replicas -and $app.readyReplicas -eq $ready -and $app.phase -eq $phase) {
            $app
        }
    }
}

function Assert-Owner($child, $uid) {
    $owner = $child.metadata.ownerReferences | Where-Object { $_.controller }
    Assert ($owner.kind -eq 'App' -and $owner.uid -eq $uid) "$($child.kind) has an unexpected Controller OwnerReference"
}

function Get-Reconciles {
    K -n $system logs $manager | ForEach-Object {
        $record = $_ | ConvertFrom-Json
        if ($record.msg -eq 'Reconcile successful' -and $record.namespace -eq $namespace -and $record.name -eq $name) {
            $record.reconcileID
        }
    }
}

$forwards = @()
$createdNamespace = $false
try {
    K -n $system rollout status $manager --timeout=120s
    K -n $system get 'deploy,pods,svc'
    $apiService = K -n $system get svc kubepilot-api -o json | ConvertFrom-Json
    Assert ($apiService.spec.type -eq 'ClusterIP' -and @($apiService.spec.ports).Count -eq 1 -and
        $apiService.spec.ports[0].port -eq 8080) 'Unexpected business Service ports'
    $managerSpec = K -n $system get $manager -o json | ConvertFrom-Json
    Assert ($managerSpec.spec.replicas -eq 1 -and $managerSpec.status.readyReplicas -eq 1) 'Expected a single Ready manager'
    $logLevel = ($managerSpec.spec.template.spec.containers[0].env | Where-Object name -eq LOG_LEVEL).value
    Assert ($logLevel -eq '5') 'Set LOG_LEVEL=5 on KubePilot for reconciliation evidence'

    foreach ($forward in @(@{target = 'svc/kubepilot-api'; ports = "${HttpPort}:8080"},
            @{target = $manager; ports = "${ProbePort}:8081"})) {
        $forwards += Start-Process kubectl -WindowStyle Hidden -PassThru -ArgumentList @(
            '--kubeconfig', ('"{0}"' -f $Kubeconfig), '-n', $system, 'port-forward', $forward.target, $forward.ports
        )
    }
    foreach ($path in '/healthz', '/readyz') {
        $health = Wait-For "Gin $path" { try { Api GET $path } catch { } }
        Write-Host "Gin $path HTTP 200 $($health | ConvertTo-Json -Compress)"
        $probe = Wait-For "Manager $path" {
            try { Invoke-WebRequest "http://127.0.0.1:$ProbePort$path" -TimeoutSec 5 } catch { }
        }
        Write-Host "Manager $path HTTP $($probe.StatusCode) $($probe.Content.Trim())"
    }
    $nodes = @(Api GET /api/v1/nodes)
    Assert (@($nodes | Where-Object status -eq Ready).Count -ge 1) 'API found no Ready node'
    Write-Host "API Ready nodes $($nodes.name -join ', ')"

    K create namespace $namespace
    $createdNamespace = $true
    $created = New-TestApp
    Assert ($created.name -eq $name -and $created.replicas -eq 2) 'Unexpected POST response'
    $ready = Wait-ForApp 2 2 Running
    $app = Get-Object app $name
    $deployment = Get-Object deployment $name
    $service = Get-Object service $name
    Assert-Owner $deployment $app.metadata.uid
    Assert-Owner $service $app.metadata.uid
    $container = $deployment.spec.template.spec.containers[0]
    Assert ($container.env[0].value -eq 'true' -and $container.resources.requests.cpu -eq '10m' -and
        $container.resources.limits.memory -eq '32Mi') 'Workload environment or resources were not applied'
    $pods = @(Api GET "/api/v1/namespaces/$namespace/pods")
    Assert ($pods.Count -eq 2 -and @($pods | Where-Object status -eq Running).Count -eq 2) 'Expected 2 Running Pods'
    $filteredPods = @(Api GET "/api/v1/namespaces/$namespace/pods?name=$($pods[0].name)")
    Assert ($filteredPods.Count -eq 1 -and $filteredPods[0].name -eq $pods[0].name) 'Expected the Pod name filter to return one match'
    $noMatches = @(Api GET "/api/v1/namespaces/$namespace/pods?name=nonexistent-pod")
    Assert ($noMatches.Count -eq 0) 'Expected no Pods for an unmatched name filter'
    Assert (@(Api GET $appsPath).Count -eq 1) 'Expected exactly one App in the list response'
    Write-Host "PASS 1 POST HTTP 202, App $($ready.phase) $($ready.readyReplicas)/2, ClusterIP $($service.spec.clusterIP), Pods $($pods.name -join ', ')"

    $scaled = Api PATCH "$appPath/scale" 200 @{replicas = 4}
    Assert ($scaled.replicas -eq 4) 'Scale response has an unexpected replica count'
    $ready = Wait-ForApp 4 4 Running
    $deployment = Get-Object deployment $name
    Assert ($deployment.spec.replicas -eq 4 -and $deployment.status.readyReplicas -eq 4) 'Deployment did not scale'
    Write-Host "PASS 2 PATCH HTTP 200, Deployment and App Ready 2 -> $($ready.readyReplicas)"

    $oldUID = $deployment.metadata.uid
    Resource delete deployment $name --wait=false
    $deployment = Wait-For 'replacement Deployment' {
        $item = Get-Object deployment $name --ignore-not-found
        if ($item -and $item.metadata.uid -ne $oldUID -and $item.status.readyReplicas -eq 4) { $item }
    }
    Assert-Owner $deployment $app.metadata.uid
    Write-Host "PASS 3 Deployment UID $oldUID -> $($deployment.metadata.uid), Ready $($deployment.status.readyReplicas)/4"

    $oldUID = $service.metadata.uid
    Resource delete service $name --wait=false
    $service = Wait-For 'replacement Service' {
        $item = Get-Object service $name --ignore-not-found
        if ($item -and $item.metadata.uid -ne $oldUID) { $item }
    }
    Assert-Owner $service $app.metadata.uid
    Write-Host "PASS 4 Service UID $oldUID -> $($service.metadata.uid), ClusterIP $($service.spec.clusterIP)"

    # Keep the replacement Pod unready long enough to observe the App status.
    $probePatch = @{
        spec = @{template = @{spec = @{containers = @(@{
            name = 'app'
            readinessProbe = @{httpGet = @{path = '/'; port = 80}; initialDelaySeconds = 8; periodSeconds = 1}
        })}}}
    }
    $patchFile = New-TemporaryFile
    try {
        $probePatch | ConvertTo-Json -Depth 10 | Set-Content $patchFile
        Resource patch deployment $name --patch-file $patchFile
    } finally {
        Remove-Item -LiteralPath $patchFile
    }
    Resource rollout status "deployment/$name" --timeout=120s
    Wait-ForApp 4 4 Running | Out-Null
    $pod = Wait-For 'four active Pods after readiness probe rollout' {
        $active = @((Get-Object pods -l $selector).items | Where-Object { !$_.metadata.deletionTimestamp })
        if ($active.Count -eq 4) { $active[0] }
    }
    Resource delete pod $pod.metadata.name --wait=false
    $degraded = Wait-ForApp 4 3 Degraded
    $deployment = Get-Object deployment $name
    Assert ($deployment.status.readyReplicas -eq 3) 'Deployment did not report 3 Ready replicas'
    Write-Host "OBSERVED 5 Pod $($pod.metadata.name) deleted, Deployment Ready 3/4, App $($degraded.phase) 3/4"
    $ready = Wait-ForApp 4 4 Running
    Write-Host "PASS 5 replacement Ready, App $($ready.phase) $($ready.readyReplicas)/4"

    Api DELETE $appPath | Out-Null
    Wait-For 'garbage collection of App and children' {
        $app = Get-Object app $name --ignore-not-found
        !$app -and (Get-Object 'deployment,service,pods' -l $selector).items.Count -eq 0
    } | Out-Null
    Wait-For 'App API 404' { try { Api GET $appPath 404 | Out-Null; $true } catch { } } | Out-Null
    Write-Host 'PASS 6 DELETE HTTP 200, App GET HTTP 404, Deployment, Service and Pods removed'

    New-TestApp | Out-Null
    Wait-ForApp 2 2 Running | Out-Null
    Resource rollout status "deployment/$name" --timeout=120s
    $before = Get-Object 'deployment,service' -l $selector
    Assert ($before.items.Count -eq 2) 'Expected exactly one Deployment and one Service'
    $beforeStatus = (Get-Object app $name).status | ConvertTo-Json -Depth 10 -Compress
    foreach ($trigger in 1..3) {
        $seen = @(Get-Reconciles)
        $annotated = Resource annotate "app/$name" "acceptance.kubepilot.io/reconcile=$trigger" --overwrite -o json | ConvertFrom-Json
        $id = Wait-For "Reconcile after annotation $trigger" {
            Get-Reconciles | Where-Object { $_ -notin $seen } | Select-Object -First 1
        }
        $after = Get-Object 'deployment,service' -l $selector
        foreach ($original in $before.items) {
            $current = $after.items | Where-Object kind -eq $original.kind
            Assert ($after.items.Count -eq 2 -and $current.metadata.uid -eq $original.metadata.uid -and
                $current.metadata.resourceVersion -eq $original.metadata.resourceVersion) "$($original.kind) changed during repeated Reconcile"
        }
        $app = Get-Object app $name
        Assert ($app.metadata.resourceVersion -eq $annotated.metadata.resourceVersion -and
            ($app.status | ConvertTo-Json -Depth 10 -Compress) -eq $beforeStatus) 'App was written after the annotation'
        Write-Host "OBSERVED 7 successful Reconcile $id on trigger $trigger, App RV $($app.metadata.resourceVersion) (annotation only), Deployment RV $($after.items[0].metadata.resourceVersion), Service RV $($after.items[1].metadata.resourceVersion)"
    }
    Write-Host 'PASS 7 three successful Reconciles, child UIDs and resourceVersions stable, App status stable'
} finally {
    foreach ($process in $forwards) {
        if (!$process.HasExited) { Stop-Process -Id $process.Id }
    }
    if ($createdNamespace) { K delete namespace $namespace --ignore-not-found --timeout=120s }
}
