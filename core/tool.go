package core

import "runtime"

func CmdType() (name, param string) {
	name = "cmd"
	param = "/c"
	if runtime.GOOS != "windows" {
		name = "bash"
		param = "-c"
	}
	return
}
