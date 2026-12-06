package main

import (
	"bufio"
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// installAppName 与 Makefile 中的 APP_NAME 保持一致
const installAppName = "plantumlviewer"

// runMakeInstall 用给定的 BINDIR / PREFIX 执行 `make install`。
// `-o build` 让 make 跳过 build 目标, 直接安装测试预先放进 BINDIR 的文件,
// 这样测试不必编译整个 GUI 程序。
func runMakeInstall(t *testing.T, binDir, prefix string) {
	t.Helper()
	cmd := exec.Command("make", "-o", "build", "install", "BINDIR="+binDir, "PREFIX="+prefix)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("make install 失败: %v\n%s", err, out)
	}
}

// requireMake 在没有 make 或不适用的平台上跳过测试
func requireMake(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("install 目标的替换语义只在类 Unix 系统上验证")
	}
	if _, err := exec.LookPath("make"); err != nil {
		t.Skip("未找到 make, 跳过")
	}
}

// TestMakeInstall_ReplacesExistingTargetWithNewFile 验证升级安装时目标是被
// 「换成新文件」而不是原地覆盖写: macOS 按 vnode 缓存代码签名, 原地覆盖
// 正在运行的旧二进制后, 新二进制会因页哈希不匹配一启动就被 SIGKILL。
func TestMakeInstall_ReplacesExistingTargetWithNewFile(t *testing.T) {
	requireMake(t)

	tmp := t.TempDir()
	binDir := filepath.Join(tmp, "bin")
	prefix := filepath.Join(tmp, "prefix")
	installDir := filepath.Join(prefix, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	built := filepath.Join(binDir, installAppName)
	target := filepath.Join(installDir, installAppName)

	// 初装: 目标目录和目标文件都不存在
	if err := os.WriteFile(built, []byte("old build\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runMakeInstall(t, binDir, prefix)
	before, err := os.Stat(target)
	if err != nil {
		t.Fatalf("初装后目标不存在: %v", err)
	}

	// 升级安装: 目标已存在
	newContent := []byte("new build, different content\n")
	if err := os.WriteFile(built, newContent, 0o644); err != nil {
		t.Fatal(err)
	}
	runMakeInstall(t, binDir, prefix)
	after, err := os.Stat(target)
	if err != nil {
		t.Fatalf("升级安装后目标不存在: %v", err)
	}

	if os.SameFile(before, after) {
		t.Error("升级安装原地覆盖了旧文件(inode 未变), 期望替换成新文件")
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, newContent) {
		t.Errorf("安装后的内容不是新构建的内容: %q", got)
	}
	if after.Mode().Perm()&0o111 == 0 {
		t.Errorf("安装后的文件不可执行: %v", after.Mode())
	}

	// 安装目录里不应留下临时文件
	entries, err := os.ReadDir(installDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != installAppName {
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Errorf("安装目录里应只有 %s, 实际: %v", installAppName, names)
	}
}

// TestMakeInstall_UpgradeWhileOldBinaryRunning 端到端复现原问题: 旧版二进制
// 还在运行时执行 `make install`, 装出来的新二进制必须能直接启动。
func TestMakeInstall_UpgradeWhileOldBinaryRunning(t *testing.T) {
	requireMake(t)
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("未找到 go, 跳过")
	}

	tmp := t.TempDir()
	srcDir := filepath.Join(tmp, "src")
	binDir := filepath.Join(tmp, "bin")
	prefix := filepath.Join(tmp, "prefix")
	for _, d := range []string{srcDir, binDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	// 一个可带参数长驻的小程序, 充当「已安装的查看器」
	const src = `package main

import (
	"fmt"
	"os"
	"time"
)

var tag = "unset"

func main() {
	fmt.Println("hello", tag)
	if len(os.Args) > 1 && os.Args[1] == "sleep" {
		time.Sleep(time.Minute)
	}
}
`
	if err := os.WriteFile(filepath.Join(srcDir, "main.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "go.mod"), []byte("module installprobe\n\ngo 1.18\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	built := filepath.Join(binDir, installAppName)
	buildProbe := func(tag string) {
		t.Helper()
		cmd := exec.Command("go", "build", "-ldflags", "-X main.tag="+tag, "-o", built, ".")
		cmd.Dir = srcDir
		cmd.Env = append(os.Environ(), "GOFLAGS=", "GOWORK=off")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("构建探针程序失败: %v\n%s", err, out)
		}
	}
	target := filepath.Join(prefix, "bin", installAppName)

	// 装旧版并让它保持运行
	buildProbe("old-version")
	runMakeInstall(t, binDir, prefix)
	running := exec.Command(target, "sleep")
	stdout, err := running.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := running.Start(); err != nil {
		t.Fatalf("启动旧版失败: %v", err)
	}
	t.Cleanup(func() {
		running.Process.Kill()
		running.Wait()
	})
	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil || !strings.Contains(line, "old-version") {
		t.Fatalf("旧版没有正常启动: %q, %v", line, err)
	}

	// 旧版仍在运行时升级安装
	buildProbe("new-version-with-a-longer-tag")
	runMakeInstall(t, binDir, prefix)

	out, err := exec.Command(target).CombinedOutput()
	if err != nil {
		t.Fatalf("升级安装后的二进制无法启动: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "new-version-with-a-longer-tag") {
		t.Errorf("升级安装后运行的不是新版: %q", out)
	}
}
