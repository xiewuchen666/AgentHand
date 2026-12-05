$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
try {
    $sid = [Security.Principal.SecurityIdentifier]::new($env:AGENTHAND_TASK_SID).Value
    $exe = $env:AGENTHAND_TASK_EXE
    $hostExe = $env:AGENTHAND_TASK_HOST
    $name = "AgentHand Local Admin $sid"
    $scheduler = New-Object -ComObject 'Schedule.Service'
    $scheduler.Connect()
    $folder = $scheduler.GetFolder('')

    function Find-Task {
        try {
            return $folder.GetTask($name)
        } catch {
            $cause = $_.Exception
            while ($null -ne $cause) {
                if ($cause.HResult -eq -2147024894) { return $null }
                $cause = $cause.InnerException
            }
            throw
        }
    }

    function Confirm-Task($task) {
        $definition = $task.Definition
        if ($definition.Actions.Count -ne 1 -or $definition.Principal.RunLevel -ne 1 -or
            $definition.Principal.LogonType -ne 3 -or $definition.Triggers.Count -ne 0) {
            throw 'The registered administrator task has an unexpected configuration.'
        }
        $principal = $definition.Principal.UserId
        if ($principal -ne $sid) {
            $principal = ([Security.Principal.NTAccount]::new($principal)).Translate([Security.Principal.SecurityIdentifier]).Value
        }
        $action = $definition.Actions.Item(1)
        $legacy = $action.Path -eq $exe -and $action.Arguments -eq 'admin-serve'
        $hosted = $action.Path -eq $hostExe -and [string]$action.Arguments -eq ''
        if ($principal -ne $sid -or -not ($legacy -or $hosted) -or
            $action.WorkingDirectory -ne [IO.Path]::GetDirectoryName($exe)) {
            throw 'The registered administrator task points to an unexpected program or user.'
        }
        $acl = [Security.AccessControl.RawSecurityDescriptor]::new($task.GetSecurityDescriptor(7))
        if ($acl.Owner.Value -ne 'S-1-5-32-544' -or
            -not ($acl.ControlFlags -band [Security.AccessControl.ControlFlags]::DiscretionaryAclProtected) -or
            $acl.DiscretionaryAcl.Count -ne 3) {
            throw 'The administrator task has an unexpected owner or access list.'
        }
        $trusted = @{}
        foreach ($entry in $acl.DiscretionaryAcl) {
            if ($entry.AceType -ne [Security.AccessControl.AceType]::AccessAllowed) {
                throw 'The administrator task has an unexpected access entry.'
            }
            $entrySID = $entry.SecurityIdentifier.Value
            $trusted[$entrySID] = $entry.AccessMask
        }
        if ($trusted['S-1-5-18'] -ne 0x1f01ff -or $trusted['S-1-5-32-544'] -ne 0x1f01ff -or
            $trusted[$sid] -notin @(0xA0000000, 0x1200a9)) {
            throw 'The administrator task grants an unexpected level of access.'
        }
    }

    function Watch-Task {
        $parent = [Diagnostics.Process]::GetProcessById([int]$env:AGENTHAND_TASK_PARENT_PID)
        try {
            # Hold the original process handle so PID reuse cannot keep the monitor alive.
            $null = $parent.Handle
            $lastAttempt = [DateTime]::MinValue
            $nextAttempt = [DateTime]::MinValue
            $delay = 5
            while (-not $parent.HasExited) {
                $approved = Find-Task
                $now = [DateTime]::UtcNow
                if ($null -eq $approved -or -not $approved.Enabled) {
                    $delay = 5
                    $nextAttempt = [DateTime]::MinValue
                } elseif ($approved.State -eq 3 -and $now -ge $nextAttempt) {
                    Confirm-Task $approved
                    if ($parent.HasExited) { break }
                    $null = $approved.Run($null)
                    $lastAttempt = $now
                    $nextAttempt = $now.AddSeconds($delay)
                    $delay = [Math]::Min($delay * 2, 60)
                } elseif ($approved.State -eq 4 -and ($now - $lastAttempt).TotalSeconds -ge 20) {
                    $delay = 5
                    $nextAttempt = [DateTime]::MinValue
                }
                if ($parent.WaitForExit(3000)) { break }
            }
        } finally {
            $parent.Dispose()
        }
    }

    if ($env:AGENTHAND_TASK_ACTION -eq 'watch') {
        Watch-Task
        exit 0
    }

    $task = Find-Task
    $security = "O:BAG:BAD:P(A;;FA;;;SY)(A;;FA;;;BA)(A;;GRGX;;;$sid)"
    switch ($env:AGENTHAND_TASK_ACTION) {
        'entry' {
            if ($null -eq $task) { 'absent'; exit 0 }
            Confirm-Task $task
            if ($task.Definition.Actions.Item(1).Path -eq $hostExe) { 'host' } else { 'legacy' }
        }
        'register' {
            if ($null -ne $task) {
                Confirm-Task $task
                if ($task.Definition.Actions.Item(1).Path -eq $hostExe) { 'stopped'; exit 0 }
                $priorXml = $task.Xml
                $wasEnabled = $task.Enabled
                $wasRunning = $task.GetInstances(0).Count -gt 0
                $definition = $task.Definition
                $action = $definition.Actions.Item(1)
                $action.Path = $hostExe
                $action.Arguments = ''
                try {
                    $task.Enabled = $false
                    if ($task.GetInstances(0).Count -gt 0) { $task.Stop(0) }
                    for ($attempt = 0; $attempt -lt 30 -and $task.GetInstances(0).Count -gt 0; $attempt++) {
                        Start-Sleep -Milliseconds 100
                    }
                    if ($task.GetInstances(0).Count -gt 0) { throw 'The legacy administrator core did not stop.' }
                    $definition.Settings.Enabled = $wasEnabled
                    $updated = $folder.RegisterTaskDefinition($name, $definition, 0x14, $sid, $null, 3, $security)
                    Confirm-Task $updated
                } catch {
                    $restored = $folder.RegisterTask($name, $priorXml, 0x14, $sid, $null, 3, $security)
                    Confirm-Task $restored
                    if ($wasEnabled -and $wasRunning) { $null = $restored.Run($null) }
                    throw
                }
                'stopped'
                exit 0
            }
            $definition = $scheduler.NewTask(0)
            $definition.RegistrationInfo.Description = 'AgentHand administrator core for local administrator clients.'
            $definition.Principal.UserId = $sid
            $definition.Principal.LogonType = 3
            $definition.Principal.RunLevel = 1
            $definition.Settings.ExecutionTimeLimit = 'PT0S'
            $definition.Settings.DisallowStartIfOnBatteries = $false
            $definition.Settings.StopIfGoingOnBatteries = $false
            $definition.Settings.MultipleInstances = 2
            $action = $definition.Actions.Create(0)
            $action.Path = $hostExe
            $action.WorkingDirectory = [IO.Path]::GetDirectoryName($exe)
            # Create only. Do not let the scheduler grant the principal write access.
            $task = $folder.RegisterTaskDefinition($name, $definition, 0x12, $sid, $null, 3, $security)
            try {
                Confirm-Task $task
            } catch {
                $folder.DeleteTask($name, 0)
                throw
            }
            'stopped'
        }
        'remove' {
            if ($null -ne $task) {
                Confirm-Task $task
                $wasEnabled = $task.Enabled
                try {
                    $task.Enabled = $false
                    if ($task.GetInstances(0).Count -gt 0) { $task.Stop(0) }
                    $folder.DeleteTask($name, 0)
                } catch {
                    $remaining = Find-Task
                    if ($null -ne $remaining) { $remaining.Enabled = $wasEnabled }
                    throw
                }
            }
            'absent'
        }
        { $_ -eq 'status' -or $_ -eq 'start' } {
            if ($null -eq $task) { 'absent'; exit 0 }
            Confirm-Task $task
            $prefix = if ($task.Definition.Actions.Item(1).Path -eq $exe) { 'legacy-' } else { '' }
            if (-not $task.Enabled) { $prefix + 'disabled'; exit 0 }
            if ($_ -eq 'start' -and $task.State -ne 4) {
                if ($task.State -ne 2) { $null = $task.Run($null) }
                for ($attempt = 0; $attempt -lt 40 -and $task.State -ne 4; $attempt++) {
                    Start-Sleep -Milliseconds 100
                }
            }
            if ($task.State -eq 4) { $prefix + 'running' } else { $prefix + 'stopped' }
        }
        default { throw 'Unknown administrator task action.' }
    }
} catch {
    [Console]::Error.WriteLine($_.Exception.Message)
    exit 1
}
