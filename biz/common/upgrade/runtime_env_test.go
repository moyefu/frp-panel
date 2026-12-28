package upgrade

import (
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

func TestCheckServiceManagerSupport(t *testing.T) {
	dockerNoSvc := RuntimeEnv{OS: "linux", IsContainer: true, ContainerRuntime: "docker", HasServiceManager: false}
	hostNoSvc := RuntimeEnv{OS: "linux", IsContainer: false, HasServiceManager: false}
	hostSystemd := RuntimeEnv{OS: "linux", IsContainer: false, HasServiceManager: true, ServiceManager: "systemd"}

	err := checkServiceManagerSupport("linux", true, "frpp-agent-v02", dockerNoSvc)
	require.Error(t, err)
	require.Contains(t, err.Error(), "docker container")

	err = checkServiceManagerSupport("linux", true, "frpp-agent-v02", hostNoSvc)
	require.Error(t, err)
	require.Contains(t, err.Error(), "systemd/openrc")

	require.NoError(t, checkServiceManagerSupport("linux", false, "frpp-agent-v02", dockerNoSvc))
	require.NoError(t, checkServiceManagerSupport("linux", true, "", dockerNoSvc))
	require.NoError(t, checkServiceManagerSupport("linux", true, "frpp-agent-v02", hostSystemd))
	require.NoError(t, checkServiceManagerSupport("windows", true, "frpp-agent-v02", hostNoSvc))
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
