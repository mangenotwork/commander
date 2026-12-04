package linux

import (
	"github.com/mangenotwork/commander/common/cmd"
	"strings"
)

func Kill(pid string, arg ...string) string {
	argStr := strings.Join(arg, " ")
	return cmd.LinuxSendCommand("kill "+ argStr+ " "+ pid)
}