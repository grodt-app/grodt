package plugins

import (
	"bytes"
	"debug/elf"
	"debug/macho"
	"encoding/binary"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/grodt-app/grodt/sdk/wire"
)

func TestBackoffGrowsByHalfASecondUpTo5sAndStartsAgainAfter30sUp(t *testing.T) {
	for _, c := range []struct {
		exits     int
		up        time.Duration
		wantExits int
		wantWait  time.Duration
	}{
		{0, time.Second, 1, 500 * time.Millisecond},
		{1, time.Second, 2, time.Second},
		{2, 29 * time.Second, 3, 1500 * time.Millisecond},
		{9, 0, 10, 5 * time.Second},
		{40, time.Second, 41, 5 * time.Second},
		{40, 30 * time.Second, 1, 500 * time.Millisecond},
		{3, time.Hour, 1, 500 * time.Millisecond},
	} {
		if exits, wait := backoff(c.exits, c.up); exits != c.wantExits || wait != c.wantWait {
			t.Errorf("backoff(%d, %s) = %d, %s; want %d, %s", c.exits, c.up, exits, wait, c.wantExits, c.wantWait)
		}
	}
}

// header writes the executable header of an ELF or Mach-O file, which is all checkBinary reads.
func header(t *testing.T, h any) string {
	t.Helper()
	var b bytes.Buffer
	if err := binary.Write(&b, binary.LittleEndian, h); err != nil {
		t.Fatal(err)
	}
	b.Write(make([]byte, 64)) // a 64-bit Mach-O header ends with 4 reserved bytes
	path := filepath.Join(t.TempDir(), "bin")
	if err := os.WriteFile(path, b.Bytes(), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func elfHeader(t *testing.T, osabi elf.OSABI, machine elf.Machine) string {
	ident := [16]byte{0x7f, 'E', 'L', 'F', byte(elf.ELFCLASS64), byte(elf.ELFDATA2LSB), byte(elf.EV_CURRENT), byte(osabi)}
	return header(t, elf.Header64{Ident: ident, Type: uint16(elf.ET_EXEC), Machine: uint16(machine),
		Version: uint32(elf.EV_CURRENT), Ehsize: 64, Phentsize: 56, Shentsize: 64})
}

func machoHeader(t *testing.T, cpu macho.Cpu) string {
	return header(t, macho.FileHeader{Magic: macho.Magic64, Cpu: cpu, Type: macho.TypeExec})
}

func TestCheckBinaryReadsTheOSAndArchitectureFromTheHeader(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, bin, platform, want string
	}{
		{"this test's own binary", self, runtime.GOOS + "-" + runtime.GOARCH, ""},
		{"linux on arm64", elfHeader(t, elf.ELFOSABI_NONE, elf.EM_AARCH64), "linux-arm64", ""},
		{"linux on amd64", elfHeader(t, elf.ELFOSABI_LINUX, elf.EM_X86_64), "linux-amd64", ""},
		{"darwin on arm64", machoHeader(t, macho.CpuArm64), "darwin-arm64", ""},
		{"another architecture", elfHeader(t, elf.ELFOSABI_NONE, elf.EM_X86_64), "linux-arm64",
			"bin/linux-arm64 is built for linux-amd64: ask the plugin's author for a linux-arm64 build"},
		{"another OS", machoHeader(t, macho.CpuArm64), "linux-arm64",
			"bin/linux-arm64 is built for darwin-arm64: ask the plugin's author for a linux-arm64 build"},
		{"Linux on a Mac", elfHeader(t, elf.ELFOSABI_NONE, elf.EM_AARCH64), "darwin-arm64",
			"bin/darwin-arm64 is built for linux-arm64: ask the plugin's author for a darwin-arm64 build"},
		{"FreeBSD", elfHeader(t, elf.ELFOSABI_FREEBSD, elf.EM_X86_64), "linux-amd64",
			"bin/linux-amd64 is built for freebsd-amd64: ask the plugin's author for a linux-amd64 build"},
		{"an architecture the core does not know", elfHeader(t, elf.ELFOSABI_NONE, elf.EM_SPARC), "linux-arm64",
			"bin/linux-arm64 is not a linux-arm64 executable: ask the plugin's author for a linux-arm64 build"},
		{"a script", header(t, []byte("#!/bin/sh\n")), "linux-arm64",
			"bin/linux-arm64 is not a linux-arm64 executable: ask the plugin's author for a linux-arm64 build"},
	} {
		err := checkBinary(c.bin, c.platform)
		if c.want == "" && err != nil || c.want != "" && (err == nil || err.Error() != c.want) {
			t.Errorf("%s: checkBinary = %v, want %q", c.name, err, c.want)
		}
	}
}

func TestTheLoopWatchdogKillsOnlyWhenEveryCallTimedOutAndTheCPUStaysBusy(t *testing.T) {
	busy := wire.Health{Calls: 1, Abandoned: 1, CPU: time.Second}
	for _, c := range []struct {
		name    string
		replies []wire.Health // one a second, CPU as used in that second
		want    bool          // looping after the last
	}{
		{"a looping call that timed out, for two seconds", []wire.Health{{}, busy, busy}, true},
		{"for only one second", []wire.Health{{}, busy}, false},
		{"the first reply, which has no second before it", []wire.Health{busy}, false},
		{"two busy seconds with an idle one between", []wire.Health{{}, busy, {Calls: 1, Abandoned: 1}, busy}, false},
		{"just over half a CPU", []wire.Health{{}, {Calls: 1, Abandoned: 1, CPU: 510 * time.Millisecond},
			{Calls: 1, Abandoned: 1, CPU: 510 * time.Millisecond}}, true},
		{"half a CPU", []wire.Health{{}, {Calls: 1, Abandoned: 1, CPU: 500 * time.Millisecond},
			{Calls: 1, Abandoned: 1, CPU: 500 * time.Millisecond}}, false},
		{"an idle call that timed out", []wire.Health{{}, {Calls: 1, Abandoned: 1}, {Calls: 1, Abandoned: 1}}, false},
		{"busy with a call that has not timed out", []wire.Health{{}, {Calls: 1, CPU: time.Second},
			{Calls: 1, CPU: time.Second}}, false},
		{"busy with a timed-out call and one that has not", []wire.Health{{}, {Calls: 2, Abandoned: 1, CPU: time.Second},
			{Calls: 2, Abandoned: 1, CPU: time.Second}}, false},
		{"busy with no call: its own goroutines", []wire.Health{{}, {CPU: time.Second}, {CPU: time.Second}}, false},
		{"two timed-out calls, busy", []wire.Health{{}, {Calls: 2, Abandoned: 2, CPU: time.Second},
			{Calls: 2, Abandoned: 2, CPU: time.Second}}, true},
	} {
		var w loopWatch
		start := time.Unix(1000, 0)
		var cpu time.Duration
		got := false
		for i, h := range c.replies {
			cpu += h.CPU
			h.CPU = cpu
			got = w.looping(h, start.Add(time.Duration(i)*time.Second))
		}
		if got != c.want {
			t.Errorf("%s: looping = %v, want %v", c.name, got, c.want)
		}
	}
}
