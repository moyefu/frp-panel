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
		{"mountinfo_containerd", false, false, "", "", "", "overlay / overlay rw,workdir=/var/lib/containerd/io", true, "docker"},
		{"cgroup_lxc", false, false, "", "", "0::/lxc/vm1", "", true, "container"},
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
