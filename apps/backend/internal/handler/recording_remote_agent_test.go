package handler

import (
	"context"
	"errors"

	pb "github.com/paasdeploy/backend/gen/go/flowdeploy/v1"
	"github.com/paasdeploy/backend/internal/agentclient"
	"github.com/paasdeploy/shared/pkg/docker"
)

// recordingRemoteAgent implements remote list, mutator, and exec seams for handler tests.
type recordingRemoteAgent struct {
	ListContainersCalls        int
	StartContainerCalls        int
	StopContainerCalls         int
	RemoveContainerCalls       int
	RunContainerHealthcheckCalls int
	ExecContainerCalls         int

	containers []*pb.ContainerInfo
	healthResp *pb.RunContainerHealthcheckResponse
	healthErr  error
	startErr   error
	stopErr    error
	removeErr  error
	execErr    error
}

func newRecordingRemoteAgent(containers []*pb.ContainerInfo) *recordingRemoteAgent {
	return &recordingRemoteAgent{
		containers: containers,
		healthResp: &pb.RunContainerHealthcheckResponse{Success: true, ExitCode: 0},
		execErr:    errors.New("stub exec stream not available in tests"),
	}
}

func (r *recordingRemoteAgent) mutatingCalls() int {
	return r.StartContainerCalls +
		r.StopContainerCalls +
		r.RemoveContainerCalls +
		r.RunContainerHealthcheckCalls +
		r.ExecContainerCalls
}

func defaultOwnershipContainers() []*pb.ContainerInfo {
	return []*pb.ContainerInfo{
		{
			Id:    "cid-owned",
			Name:  "api-a",
			Image: "img:v1",
			Labels: map[string]string{
				docker.LabelPaasDeployApp: "api-a",
			},
		},
		{
			Id:    "cid-foreign",
			Name:  "api-b",
			Image: "img:v2",
			Labels: map[string]string{
				docker.LabelPaasDeployApp: "api-b",
			},
		},
	}
}

func (r *recordingRemoteAgent) ListContainers(context.Context, string, int, bool, string) ([]*pb.ContainerInfo, error) {
	r.ListContainersCalls++
	return r.containers, nil
}

func (r *recordingRemoteAgent) StartContainer(context.Context, string, int, string) error {
	r.StartContainerCalls++
	return r.startErr
}

func (r *recordingRemoteAgent) StopContainer(context.Context, string, int, string) error {
	r.StopContainerCalls++
	return r.stopErr
}

func (r *recordingRemoteAgent) RemoveContainer(context.Context, string, int, string, bool) error {
	r.RemoveContainerCalls++
	return r.removeErr
}

func (r *recordingRemoteAgent) RunContainerHealthcheck(context.Context, string, int, string) (*pb.RunContainerHealthcheckResponse, error) {
	r.RunContainerHealthcheckCalls++
	if r.healthErr != nil {
		return nil, r.healthErr
	}
	return r.healthResp, nil
}

func (r *recordingRemoteAgent) ExecContainer(context.Context, string, int) (*agentclient.ExecContainerStream, error) {
	r.ExecContainerCalls++
	if r.execErr != nil {
		return nil, r.execErr
	}
	return nil, errors.New("stub exec requires execErr")
}
