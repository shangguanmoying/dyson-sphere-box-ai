# 职责：等待旧进程退出后安装并启动新版，拉起失败时回滚。
# 使用：由 StartAfterExit 传入本地生成的 plan；边界：只处理明确的暂存、备份和目标路径。
$ErrorActionPreference = 'Stop'
$target = [string]$plan.target
$directory = [string]$plan.directory
$staged = [IO.Path]::Combine($directory, 'update.exe')
$backup = [IO.Path]::Combine($directory, 'previous.exe')
$ready = [IO.Path]::Combine($directory, 'ready')
$parent = [Diagnostics.Process]::GetProcessById([int]$plan.parentPID)
$null = $parent.Handle
[IO.File]::WriteAllText($ready, 'ready')
$parent.WaitForExit()
$parent.Dispose()

# 职责：等待短暂的文件共享冲突消失；使用：替换与回滚；边界：最多等 5 秒，其他错误立即返回。
function Move-UpdateFile([string]$source, [string]$destination) {
    for ($attempt = 0; ; $attempt++) {
        try {
            [IO.File]::Move($source, $destination)
            return
        } catch {
            $cause = $_.Exception.InnerException
            if ($attempt -ge 50 -or $cause -isnot [IO.IOException] -or ($cause.HResult -band 0xffff) -notin 32, 33) {
                throw
            }
            Start-Sleep -Milliseconds 100
        }
    }
}

$workingDirectory = [IO.Path]::GetDirectoryName($target)
$replacementInstalled = $false
try {
    Move-UpdateFile $target $backup
    Move-UpdateFile $staged $target
    $replacementInstalled = $true
    $process = Start-Process -FilePath $target -WorkingDirectory $workingDirectory -PassThru
    try {
        # 等待短暂的启动窗口，以识别进程已创建却立即退出的情况。
        if ($process.WaitForExit(1500)) {
            throw "新版在启动时退出 (退出码 $($process.ExitCode))"
        }
    } finally {
        $process.Dispose()
    }
} catch {
    $reason = $_.Exception.Message
    try {
        if ([IO.File]::Exists($backup)) {
            if ($replacementInstalled) {
                Move-UpdateFile $target $staged
            }
            Move-UpdateFile $backup $target
        }
        if ([IO.File]::Exists($target)) {
            Start-Process -FilePath $target -WorkingDirectory $workingDirectory
        }
    } catch {
        $reason += [Environment]::NewLine + "恢复或启动旧版失败：" + $_.Exception.Message
        if ([IO.File]::Exists($backup)) {
            $reason += [Environment]::NewLine + "旧版备份位置：" + $backup
        }
    }
    $errorPath = $target + '.update-error.txt'
    try {
        [IO.File]::WriteAllText($errorPath, $reason, [Text.Encoding]::UTF8)
        $reason += [Environment]::NewLine + "错误详情：" + $errorPath
    } catch {
        Write-Warning $_.Exception.Message
    }
    Add-Type -AssemblyName System.Windows.Forms
    [Windows.Forms.MessageBox]::Show("更新未完成：" + $reason, '戴森球盒子更新', 'OK', 'Error') | Out-Null
    exit 1
}

# 新版已经拉起，清理失败只保留辅助文件，不触发安装失败或回滚。
$legacyBackup = [IO.Path]::Combine($workingDirectory, '.' + [IO.Path]::GetFileName($target) + '.old')
foreach ($path in @($backup, $legacyBackup, $ready)) {
    try { [IO.File]::Delete($path) } catch { Write-Warning $_.Exception.Message }
}
try { [IO.Directory]::Delete($directory, $false) } catch { Write-Warning $_.Exception.Message }
