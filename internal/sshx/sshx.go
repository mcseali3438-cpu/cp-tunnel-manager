// Package sshx: اجرای دستور روی سرورها — فقط از اطلاعات inventory، بدون مقدار هاردکد.
package sshx

import (
	"fmt"
	"os/exec"
	"strings"
	"time"
)

type Creds struct {
	Host string
	User string
	Pass string
	Key  string
}

func (c Creds) build(args []string) *exec.Cmd {
	var cmd *exec.Cmd
	if c.Key != "" {
		cmd = exec.Command("ssh",
			"-i", c.Key,
			"-o", "StrictHostKeyChecking=no",
			"-o", "ConnectTimeout=15",
			fmt.Sprintf("%s@%s", c.User, c.Host),
		)
	} else {
		cmd = exec.Command("sshpass", "-p", c.Pass, "ssh",
			"-o", "StrictHostKeyChecking=no",
			"-o", "ConnectTimeout=15",
			fmt.Sprintf("%s@%s", c.User, c.Host),
		)
	}
	cmd.Args = append(cmd.Args, args...)
	return cmd
}

// Run دستور را اجرا می‌کند و stdout/exit code را برمی‌گرداند.
func Run(c Creds, script string, timeout time.Duration) (string, int, error) {
	cmd := c.build([]string{script})
	out, err := runWithTimeout(cmd, timeout)
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
		err = nil
	}
	return out, code, err
}

// Upload محتوای فایل را با stdin به مسیر مقصد روی سرور می‌نویسد.
func Upload(c Creds, content, dest string) error {
	cmd := c.build([]string{"cat > " + dest})
	cmd.Stdin = strings.NewReader(content)
	_, err := runWithTimeout(cmd, 30*time.Second)
	return err
}

func runWithTimeout(cmd *exec.Cmd, timeout time.Duration) (string, error) {
	done := make(chan struct{})
	var out strings.Builder
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Start(); err != nil {
		return "", err
	}
	go func() { _ = cmd.Wait(); close(done) }()
	select {
	case <-done:
		return out.String(), nil
	case <-time.After(timeout):
		_ = cmd.Process.Kill()
		return out.String(), fmt.Errorf("ssh timeout")
	}
}
