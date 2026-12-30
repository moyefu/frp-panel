package upgrade

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDetectContainerFromProbes(t *testing.T) {
	cases := []struct {
		name      string
		dockerEnv bool
		podmanEnv bool
		k8sHost   string
		envVal    string
		cgroup    string
		mountinfo string
		wantIs    bool
		wantRT    string
	}{
		{"host", false, false, "", "", "0::/\n", "1 0 8:1 / / rw", false, ""},
		{"dockerenv", true, false, "", "", "", "", true, "docker"},
		{"podmanenv", false, true, "", "", "", "", true, "podman"},
		{"k8s_env", false, false, "10.96.0.1", "", "", "", true, "kubernetes"},
		{"container_env", false, false, "", "Podman", "", "", true, "podman"},
		{"cgroup_kubepods", false, false, "", "", "0::/kubepods/burstable/pod-1", "", true, "kubernetes"},
		{"cgroup_docker", false, false, "", "", "12:pids:/docker/abcdef", "", true, "docker"},
		{"mountinfo_containerd", false, false, "", "", "", "42 30 0:40 / / rw,relatime - overlay overlay rw,workdir=/var/lib/containerd/io", true, "docker"},
		{"cgroup_lxc", false, false, "", "", "0::/lxc/vm1", "", true, "container"},
		{
			"host_running_docker_containers",
			false,
			false,
			"",
			"",
			"0::/init.scope\n0::/system.slice/frpp-agent-v02.service\n",
			"30 1 253:1 / / rw,relatime shared:1 - ext4 /dev/vda1 rw,discard\n" +
				"488 30 0:48 / /var/lib/docker/rootfs/overlayfs/ff17a68d rw,relatime shared:420 - overlay overlay rw,lowerdir=/var/lib/containerd/io.containerd.snapshotter.v1.overlayfs/snapshots/104/fs\n" +
				"500 28 0:4 net:[4026531840] /run/docker/netns/default rw shared:432 - nsfs nsfs rw\n",
			false,
			"",
		},
		{
			"container_etc_hosts_docker",
			false,
			false,
			"",
			"",
			"0::/\n",
			"45 30 253:1 /var/lib/docker/containers/abc/hosts /etc/hosts rw,relatime - ext4 /dev/vda1 rw\n",
			true,
			"docker",
		},
		{
			"container_etc_resolv_k8s",
			false,
			false,
			"",
			"",
			"0::/\n",
			"46 30 253:1 /var/lib/kubelet/pods/123/etc-hosts /etc/resolv.conf rw,relatime - ext4 /dev/vda1 rw\n",
			true,
			"kubernetes",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotIs, gotRT := detectContainerFromProbes(tc.dockerEnv, tc.podmanEnv, tc.k8sHost, tc.envVal, tc.cgroup, tc.mountinfo)
			require.Equal(t, tc.wantIs, gotIs)
			require.Equal(t, tc.wantRT, gotRT)
		})
	}
}

func TestResolveRestartMode(t *testing.T) {
	containerNoSvc := RuntimeEnv{OS: "linux", IsContainer: true, ContainerRuntime: "docker", HasServiceManager: false, LaunchMode: "container"}
	containerBg := RuntimeEnv{OS: "linux", IsContainer: true, ContainerRuntime: "kubernetes", HasServiceManager: false, LaunchMode: "direct"}
	hostNoSvc := RuntimeEnv{OS: "linux", IsContainer: false, HasServiceManager: false, LaunchMode: "direct"}
	hostDirectWithSvcMgr := RuntimeEnv{OS: "linux", IsContainer: false, HasServiceManager: true, ServiceManager: "systemd", LaunchMode: "direct"}
	hostSystemd := RuntimeEnv{OS: "linux", IsContainer: false, HasServiceManager: true, ServiceManager: "systemd", LaunchMode: "service"}
	hostProcd := RuntimeEnv{OS: "linux", IsContainer: false, HasServiceManager: true, ServiceManager: "procd", LaunchMode: "service"}
	winDirect := RuntimeEnv{OS: "windows", HasServiceManager: true, ServiceManager: "windows-service", LaunchMode: "direct"}
	winSvc := RuntimeEnv{OS: "windows", HasServiceManager: true, ServiceManager: "windows-service", LaunchMode: "service"}

	installed := func(string) bool { return true }
	notInstalled := func(string) bool { return false }

	// Disabled restart -> none
	mode, err := resolveRestartMode("linux", Options{RestartService: false, ServiceName: "frpp-agent-v02"}, containerNoSvc, 1, installed)
	require.NoError(t, err)
	require.Equal(t, restartModeNone, mode)

	// Container PID 1 without service manager -> error
	_, err = resolveRestartMode("linux", Options{RestartService: true, ServiceName: "frpp-agent-v02"}, containerNoSvc, 1, notInstalled)
	require.Error(t, err)
	require.Contains(t, err.Error(), "PID 1")

	// Container background process (PID > 1) -> direct restart
	mode, err = resolveRestartMode("linux", Options{RestartService: true, ServiceName: "frpp-agent-v02"}, containerBg, 42, notInstalled)
	require.NoError(t, err)
	require.Equal(t, restartModeDirect, mode)

	// Host without service manager -> direct restart
	mode, err = resolveRestartMode("linux", Options{RestartService: true, ServiceName: "frpp-agent-v02"}, hostNoSvc, 100, notInstalled)
	require.NoError(t, err)
	require.Equal(t, restartModeDirect, mode)

	// Host with service manager, but launched directly via CLI -> direct restart
	mode, err = resolveRestartMode("linux", Options{RestartService: true, ServiceName: "frpp-agent-v02"}, hostDirectWithSvcMgr, 100, installed)
	require.NoError(t, err)
	require.Equal(t, restartModeDirect, mode)

	// Host managed by systemd/procd with service installed -> service restart
	mode, err = resolveRestartMode("linux", Options{RestartService: true, ServiceName: "frpp-agent-v02"}, hostSystemd, 100, installed)
	require.NoError(t, err)
	require.Equal(t, restartModeService, mode)

	mode, err = resolveRestartMode("linux", Options{RestartService: true, ServiceName: "frpp-agent-v02"}, hostProcd, 100, installed)
	require.NoError(t, err)
	require.Equal(t, restartModeService, mode)

	// Windows direct vs service
	mode, err = resolveRestartMode("windows", Options{RestartService: true, ServiceName: "frpp-agent-v02"}, winDirect, 100, installed)
	require.NoError(t, err)
	require.Equal(t, restartModeDirect, mode)

	mode, err = resolveRestartMode("windows", Options{RestartService: true, ServiceName: "frpp-agent-v02"}, winSvc, 100, installed)
	require.NoError(t, err)
	require.Equal(t, restartModeService, mode)

	// Service name empty or service not installed -> direct restart
	mode, err = resolveRestartMode("linux", Options{RestartService: true, ServiceName: ""}, hostSystemd, 100, installed)
	require.NoError(t, err)
	require.Equal(t, restartModeDirect, mode)

	mode, err = resolveRestartMode("linux", Options{RestartService: true, ServiceName: "frpp-agent-v02"}, hostSystemd, 100, notInstalled)
	require.NoError(t, err)
	require.Equal(t, restartModeDirect, mode)
}

func TestPIDFileMatches(t *testing.T) {
	require.True(t, pidFileMatches("15989\n", 15989))
	require.True(t, pidFileMatches("  15989  ", 15989))
	require.False(t, pidFileMatches("15990\n", 15989))
	require.False(t, pidFileMatches("", 15989))
	require.False(t, pidFileMatches("not-a-pid", 15989))
	require.False(t, pidFileMatches("0", 0))
}

func TestDetectLinuxManagedByService(t *testing.T) {
	// iStoreOS / OpenWrt SysVinit service with matching pidfile -> service
	managed := detectLinuxManagedByService(false, 15989, 1, "", "", "0::/services/dropbear/instance1", "procd", true)
	require.True(t, managed)
	require.Equal(t, "service", detectLinuxLaunchMode(false, 15989, managed))

	// Same host without matching pidfile -> direct
	managed = detectLinuxManagedByService(false, 15989, 1, "", "", "0::/services/dropbear/instance1", "procd", false)
	require.False(t, managed)
	require.Equal(t, "direct", detectLinuxLaunchMode(false, 15989, managed))

	// procd / cgroup service path
	require.True(t, detectLinuxManagedByService(false, 123, 1, "", "", "0::/services/frpp-agent-v02", "procd", false))

	// systemd via INVOCATION_ID or cgroup .service
	require.True(t, detectLinuxManagedByService(false, 200, 1, "abc123", "", "0::/", "systemd", false))
	require.True(t, detectLinuxManagedByService(false, 200, 1, "", "", "0::/system.slice/frpp-agent-v02.service", "systemd", false))

	// OpenRC via RC_SVCNAME
	require.True(t, detectLinuxManagedByService(false, 300, 1, "", "frpp-agent-v02", "0::/", "init", false))

	// Container background process (PID > 1) -> direct
	managed = detectLinuxManagedByService(true, 662, 1, "", "", "0::/kubepods/pod-1", "s6-svscan", false)
	require.False(t, managed)
	require.Equal(t, "direct", detectLinuxLaunchMode(true, 662, managed))

	// Container PID 1 -> container
	managed = detectLinuxManagedByService(true, 1, 0, "", "", "0::/docker/abc", "", false)
	require.False(t, managed)
	require.Equal(t, "container", detectLinuxLaunchMode(true, 1, managed))
}

func TestExtractPID1Name(t *testing.T) {
	require.Equal(t, "procd", extractPID1Name("procd\n", "/sbin/procd\x00"))
	require.Equal(t, "procd", extractPID1Name("", "/sbin/procd\x00"))
	require.Equal(t, "systemd", extractPID1Name("", "/lib/systemd/systemd\x00--system\x00"))
	require.Equal(t, "", extractPID1Name("", ""))
}

func TestDetectLinuxServiceManagerFromProbes(t *testing.T) {
	cases := []struct {
		name    string
		probes  linuxServiceManagerProbes
		wantHas bool
		wantMgr string
	}{
		{
			name:    "systemd_host",
			probes:  linuxServiceManagerProbes{HasSystemdRunDir: true, HasSystemctl: true, PID1Name: "systemd"},
			wantHas: true,
			wantMgr: "systemd",
		},
		{
			name:    "systemd_lxc_container",
			probes:  linuxServiceManagerProbes{IsContainer: true, HasSystemdRunDir: true, HasSystemctl: true, PID1Name: "systemd"},
			wantHas: true,
			wantMgr: "systemd",
		},
		{
			name:    "openrc_host",
			probes:  linuxServiceManagerProbes{HasRCService: true, HasOpenRCRunDir: true, PID1Name: "init"},
			wantHas: true,
			wantMgr: "openrc",
		},
		{
			name:    "openrc_unused_in_docker",
			probes:  linuxServiceManagerProbes{IsContainer: true, HasRCService: true, HasOpenRCRunDir: false, PID1Name: "frp-panel"},
			wantHas: false,
			wantMgr: "",
		},
		{
			name:    "procd_istoreos_openwrt",
			probes:  linuxServiceManagerProbes{PID1Name: "procd", HasProcdBin: true, HasInitD: true, HasServiceBin: true, HasRCDir: true, HasFrppInitD: true},
			wantHas: true,
			wantMgr: "procd",
		},
		{
			name:    "procd_bin_fallback_host",
			probes:  linuxServiceManagerProbes{HasProcdBin: true, HasInitD: true},
			wantHas: true,
			wantMgr: "procd",
		},
		{
			name:    "upstart_host",
			probes:  linuxServiceManagerProbes{HasInitctl: true, HasEtcInit: true, PID1Name: "init"},
			wantHas: true,
			wantMgr: "upstart",
		},
		{
			name:    "sysvinit_host",
			probes:  linuxServiceManagerProbes{HasInitD: true, HasServiceBin: true, PID1Name: "init"},
			wantHas: true,
			wantMgr: "sysvinit",
		},
		{
			name:    "docker_with_initd_and_service_not_misdetected",
			probes:  linuxServiceManagerProbes{IsContainer: true, PID1Name: "frp-panel", HasInitD: true, HasServiceBin: true},
			wantHas: false,
			wantMgr: "",
		},
		{
			name:    "docker_with_tini_not_misdetected",
			probes:  linuxServiceManagerProbes{IsContainer: true, PID1Name: "tini", HasInitD: true, HasServiceBin: true, HasRCDir: true},
			wantHas: false,
			wantMgr: "",
		},
		{
			name:    "runit_host",
			probes:  linuxServiceManagerProbes{HasRunit: true, PID1Name: "runit"},
			wantHas: true,
			wantMgr: "runit",
		},
		{
			name:    "s6_host",
			probes:  linuxServiceManagerProbes{HasS6: true, PID1Name: "s6-svscan"},
			wantHas: true,
			wantMgr: "s6",
		},
		{
			name:    "plain_host_no_manager",
			probes:  linuxServiceManagerProbes{PID1Name: "sh"},
			wantHas: false,
			wantMgr: "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotHas, gotMgr := detectLinuxServiceManagerFromProbes(tc.probes)
			require.Equal(t, tc.wantHas, gotHas)
			require.Equal(t, tc.wantMgr, gotMgr)
		})
	}
}

func TestTrackerRuntimeEnv(t *testing.T) {
	tr := NewTracker()
	tr.RecordRuntimeEnv("a1", RuntimeEnv{OS: "linux", Arch: "amd64", IsContainer: true, ContainerRuntime: "docker"})
	env, ok := tr.GetRuntimeEnv("a1")
	require.True(t, ok)
	require.True(t, env.IsContainer)
	require.Equal(t, "docker", env.ContainerRuntime)

	many := tr.GetManyRuntimeEnvs([]string{"a1", "missing"})
	require.Len(t, many, 1)
	require.Contains(t, many, "a1")
}

func TestFormatLinuxOS(t *testing.T) {
	cases := []struct {
		name         string
		osRelease    string
		fallbackPlat string
		fallbackVer  string
		wantName     string
		wantVer      string
		wantPretty   string
	}{
		{"ubuntu", "ID=ubuntu\nNAME=\"Ubuntu\"\nVERSION_ID=\"22.04\"\n", "", "", "Ubuntu", "22.04", "Ubuntu 22.04"},
		{"kali", "ID=kali\nNAME=\"Kali GNU/Linux\"\nVERSION_ID=\"2024.4\"\n", "", "", "Kali", "2024.4", "Kali 2024.4"},
		{"centos", "ID=\"centos\"\nNAME=\"CentOS Linux\"\nVERSION_ID=\"7\"\n", "", "", "CentOS", "7", "CentOS 7"},
		{"debian", "ID=debian\nNAME=\"Debian GNU/Linux\"\nVERSION_ID=\"12\"\n", "", "", "Debian", "12", "Debian 12"},
		{"alpine", "ID=alpine\nNAME=\"Alpine Linux\"\nVERSION_ID=3.21.3\n", "", "", "Alpine", "3.21.3", "Alpine 3.21.3"},
		{"rocky", "ID=\"rocky\"\nNAME=\"Rocky Linux\"\nVERSION_ID=\"9.4\"\n", "", "", "Rocky", "9.4", "Rocky 9.4"},
		{"opensuse", "ID=\"opensuse-leap\"\nNAME=\"openSUSE Leap\"\nVERSION_ID=\"15.6\"\n", "", "", "openSUSE", "15.6", "openSUSE 15.6"},
		{"arch_rolling", "ID=arch\nNAME=\"Arch Linux\"\n", "", "", "Arch", "", "Arch"},
		{"istoreos", "ID=\"istoreos\"\nNAME=\"iStoreOS\"\nVERSION_ID=\"24.10.0-rc4\"\n", "", "", "iStoreOS", "24.10.0-rc4", "iStoreOS 24.10.0-rc4"},
		{"custom_name", "ID=customos\nNAME=\"Custom GNU/Linux\"\nVERSION_ID=\"2.0\"\n", "", "", "Custom", "2.0", "Custom 2.0"},
		{"fallback", "", "ubuntu", "24.04", "Ubuntu", "24.04", "Ubuntu 24.04"},
		{"empty", "", "", "", "Linux", "", "Linux"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			n, v, p := formatLinuxOS(tc.osRelease, tc.fallbackPlat, tc.fallbackVer)
			require.Equal(t, tc.wantName, n)
			require.Equal(t, tc.wantVer, v)
			require.Equal(t, tc.wantPretty, p)
		})
	}
}

func TestFormatWindowsOS(t *testing.T) {
	cases := []struct {
		name       string
		platform   string
		version    string
		wantName   string
		wantVer    string
		wantPretty string
	}{
		{"win7_sp1", "Microsoft Windows 7 Ultimate", "Service Pack 1 Build 7601", "Windows 7", "SP1", "Windows 7 SP1"},
		{"win10_22h2", "Microsoft Windows 10 Pro", "22H2 Build 19045", "Windows 10", "22H2", "Windows 10 22H2"},
		{"win10_promoted_to_win11", "Microsoft Windows 10 Pro", "23H2 Build 22631", "Windows 11", "23H2", "Windows 11 23H2"},
		{"win10_triplet_promoted", "Microsoft Windows 10 Home", "10.0.22621", "Windows 11", "", "Windows 11"},
		{"win11_24h2", "Microsoft Windows 11 Pro", "24H2 Build 26100", "Windows 11", "24H2", "Windows 11 24H2"},
		{"win_server_2022", "Microsoft Windows Server 2022 Standard", "21H2 Build 20348", "Windows Server 2022", "21H2", "Windows Server 2022 21H2"},
		{"win_server_2012_r2", "Microsoft Windows Server 2012 R2 Datacenter", "Build 9600", "Windows Server 2012 R2", "", "Windows Server 2012 R2"},
		{"empty", "", "", "Windows", "", "Windows"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			n, v, p := formatWindowsOS(tc.platform, tc.version)
			require.Equal(t, tc.wantName, n)
			require.Equal(t, tc.wantVer, v)
			require.Equal(t, tc.wantPretty, p)
		})
	}
}

func TestFormatDarwinOS(t *testing.T) {
	n, v, p := formatDarwinOS("15.2")
	require.Equal(t, "macOS", n)
	require.Equal(t, "15.2", v)
	require.Equal(t, "macOS 15.2", p)

	n, v, p = formatDarwinOS("")
	require.Equal(t, "macOS", n)
	require.Equal(t, "", v)
	require.Equal(t, "macOS", p)
}

func TestDetectRuntimeEnvPopulatesOS(t *testing.T) {
	env := DetectRuntimeEnv()
	t.Logf("DetectRuntimeEnv: os=%s arch=%s name=%q version=%q pretty=%q hasWorkerd=%v path=%q", env.OS, env.Arch, env.OSName, env.OSVersion, env.OSPretty, env.HasWorkerd != nil && *env.HasWorkerd, env.WorkerdPath)
	require.NotEmpty(t, env.OS)
	require.NotEmpty(t, env.OSName)
	require.NotEmpty(t, env.OSPretty)
	require.NotNil(t, env.HasWorkerd)
	require.Contains(t, []string{"full", "agent"}, env.BinaryType)
}

func TestFindWorkerdBinary(t *testing.T) {
	tmp := t.TempDir()
	cwdDir := filepath.Join(tmp, "cwd")
	exeDir := filepath.Join(tmp, "exe")
	require.NoError(t, os.MkdirAll(cwdDir, 0755))
	require.NoError(t, os.MkdirAll(exeDir, 0755))

	// Configured path wins when present.
	custom := filepath.Join(tmp, "custom-workerd.exe")
	require.NoError(t, os.WriteFile(custom, []byte("bin"), 0755))
	require.Equal(t, custom, findWorkerdBinary("windows", custom, cwdDir, filepath.Join(exeDir, "frpp.exe")))

	// Windows .exe suffix fallback on configured path.
	require.Equal(t, custom, findWorkerdBinary("windows", filepath.Join(tmp, "custom-workerd"), cwdDir, filepath.Join(exeDir, "frpp.exe")))

	// Missing directory with same name should be ignored.
	require.NoError(t, os.MkdirAll(filepath.Join(cwdDir, "workerd.exe"), 0755))
	exeWorkerd := filepath.Join(exeDir, "workerd.exe")
	require.NoError(t, os.WriteFile(exeWorkerd, []byte("bin"), 0755))
	require.Equal(t, exeWorkerd, findWorkerdBinary("windows", "", cwdDir, filepath.Join(exeDir, "frpp.exe")))

	// Unix executable inside cwd (POSIX exec bits only apply off Windows).
	if runtime.GOOS != "windows" {
		unixCwd := filepath.Join(tmp, "unix-cwd")
		require.NoError(t, os.MkdirAll(unixCwd, 0755))
		unixWorkerd := filepath.Join(unixCwd, "workerd")
		require.NoError(t, os.WriteFile(unixWorkerd, []byte("#!/bin/sh\n"), 0755))
		require.Equal(t, unixWorkerd, findWorkerdBinary("linux", "", unixCwd, ""))
	}

	// Missing everywhere returns empty (when not on PATH; check isolated fake name scenario indirectly).
	emptyDir := filepath.Join(tmp, "empty")
	require.NoError(t, os.MkdirAll(emptyDir, 0755))
	got := findWorkerdBinary("windows", filepath.Join(tmp, "does-not-exist"), emptyDir, filepath.Join(emptyDir, "frpp.exe"))
	if got != "" {
		require.FileExists(t, got)
	}
}

func TestRuntimeEnvHasWorkerdJSON(t *testing.T) {
	legacy := RuntimeEnv{OS: "linux", Arch: "amd64"}
	raw, err := json.Marshal(legacy)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "has_workerd")

	f := false
	missing := RuntimeEnv{OS: "windows", Arch: "amd64", HasWorkerd: &f}
	raw, err = json.Marshal(missing)
	require.NoError(t, err)
	require.Contains(t, string(raw), `"has_workerd":false`)

	trVal := true
	present := RuntimeEnv{OS: "windows", Arch: "amd64", HasWorkerd: &trVal, WorkerdPath: `D:\frpp\workerd.exe`, HasWireGuard: &f}
	raw, err = json.Marshal(present)
	require.NoError(t, err)
	require.Contains(t, string(raw), `"has_workerd":true`)
	require.Contains(t, string(raw), `"workerd_path"`)
	require.Contains(t, string(raw), `"has_wireguard":false`)
}

func TestTrackerMarkWorkerdInstalled(t *testing.T) {
	tr := NewTracker()
	f := false
	tr.RecordRuntimeEnv("a1", RuntimeEnv{OS: "windows", Arch: "amd64", HasWorkerd: &f})

	tr.MarkWorkerdInstalled("a1", `D:\frpp\workerd.exe`)
	env, ok := tr.GetRuntimeEnv("a1")
	require.True(t, ok)
	require.NotNil(t, env.HasWorkerd)
	require.True(t, *env.HasWorkerd)
	require.Equal(t, `D:\frpp\workerd.exe`, env.WorkerdPath)

	// Calling with empty path preserves installed=true.
	tr.MarkWorkerdInstalled("a1", "")
	env, ok = tr.GetRuntimeEnv("a1")
	require.True(t, ok)
	require.True(t, *env.HasWorkerd)
	require.Equal(t, `D:\frpp\workerd.exe`, env.WorkerdPath)

	// Unknown agent is a no-op.
	tr.MarkWorkerdInstalled("missing", "/usr/local/bin/workerd")
	_, ok = tr.GetRuntimeEnv("missing")
	require.False(t, ok)
}
