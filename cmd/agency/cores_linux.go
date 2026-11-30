package main

import (
	"log"

	"golang.org/x/sys/unix"
)

// allowCores lifts the tmux server's core size limit to its hard limit, so a
// crash leaves a core in the server's working directory for apport to keep.
func allowCores(pid int) {
	var limit unix.Rlimit
	if err := unix.Prlimit(pid, unix.RLIMIT_CORE, nil, &limit); err != nil {
		log.Printf("cores: reading tmux's limit: %v", err)
		return
	}
	limit.Cur = limit.Max
	if err := unix.Prlimit(pid, unix.RLIMIT_CORE, &limit, nil); err != nil {
		log.Printf("cores: raising tmux's limit: %v", err)
	}
}
