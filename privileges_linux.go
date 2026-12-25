package main

import (
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
)

// In Docker, Frontarr starts as root only to make its data folder its own,
// then gives up root for good before it opens anything or listens. That way
// the compose file needs no helper container and no "user:" line.
//
// It only happens when Frontarr runs as root with DATA_DIR set, which is how
// the image starts it. Started as another user, nothing changes.

const defaultID = 65532

// idFromEnv reads PUID or PGID, as linuxserver images do.
func idFromEnv(k string) int {
	if n, err := strconv.Atoi(os.Getenv(k)); err == nil && n > 0 {
		return n
	}
	return defaultID
}

// ownAll gives dir and everything in it to uid:gid, touching only what is
// someone else's, so a second start is quick. It returns how many it changed.
func ownAll(dir string, uid, gid int) (int, error) {
	n := 0
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if st, ok := info.Sys().(*syscall.Stat_t); ok && (int(st.Uid) != uid || int(st.Gid) != gid) {
			if err := os.Lchown(p, uid, gid); err != nil {
				return err
			}
			n++
		}
		return nil
	})
	return n, err
}

// dropRoot runs first thing in main.
func dropRoot() {
	dir := os.Getenv("DATA_DIR")
	if os.Getuid() != 0 || dir == "" || os.Getenv("PUID") == "0" {
		checkWritable(dir)
		return
	}
	// A stack that runs it as root on purpose, without the right to change
	// owners or users (cap_drop: ALL), keeps working as root, as before.
	keep := func(why string) {
		log.Printf("Staying root, as before: %s. Give the container CHOWN, SETUID and SETGID, or set PUID=0 to hide this.", why)
		checkWritable(dir)
	}
	uid, gid := idFromEnv("PUID"), idFromEnv("PGID")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		log.Fatalf("data folder %s: %v", dir, err)
	}
	if n, err := ownAll(dir, uid, gid); errors.Is(err, syscall.EPERM) {
		keep("not allowed to change who owns " + dir)
		return
	} else if err != nil {
		log.Fatalf("Couldn't make the data folder %s belong to %d:%d: %v", dir, uid, gid, err)
	} else if n > 0 {
		log.Printf("Data folder: gave %d files and folders to %d:%d", n, uid, gid)
	}
	// Go applies these to every thread of the program.
	if err := syscall.Setgroups(nil); err != nil {
		keep("not allowed to change user")
		return
	}
	if err := syscall.Setgid(gid); err != nil {
		keep("not allowed to change user")
		return
	}
	if err := syscall.Setuid(uid); err != nil {
		syscall.Setgid(0)
		keep("not allowed to change user")
		return
	}
	if os.Getuid() == 0 || os.Geteuid() == 0 {
		log.Fatal("still root after giving it up; stopping")
	}
	checkWritable(dir)
}

// checkWritable stops with a clear message when the data folder can't be
// written, instead of failing later on the database.
func checkWritable(dir string) {
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o700); err != nil && !os.IsExist(err) {
		log.Fatalf("data folder %s: %v", dir, err)
	}
	f, err := os.CreateTemp(dir, ".write-test-*")
	if err != nil {
		log.Fatalf("Frontarr (user %d:%d) can't write to %s: %v\n"+
			"Fix it on the host with: sudo chown -R %d:%d <the folder mounted at %s>\n"+
			"or remove the \"user:\" line so Frontarr can fix it by itself.",
			os.Getuid(), os.Getgid(), dir, err, os.Getuid(), os.Getgid(), dir)
	}
	f.Close()
	os.Remove(f.Name())
}
