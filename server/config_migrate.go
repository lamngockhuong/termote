package main

import (
	"errors"
	"log"
	"time"
)

// configMigrateDelay is how long serve runs before it saves a config from
// before hashes again, with its passwords hashed (saveConfig): longer than
// any wait of update for the new version's health, so an update that rolls
// back to a version that cannot read hashes still finds the config it
// reads. start, restart and container up save it at once: the user runs the
// new version on purpose there.
const configMigrateDelay = 10 * time.Minute

// migrateConfigLater runs in serve: after delay, and again after each delay
// while the lifecycle lock is busy, it hashes the saved passwords
// (migrateConfig). A save that fails is logged once and not tried again: the
// server keeps running with the config as it is.
func (c *cli) migrateConfigLater(delay time.Duration) {
	for {
		time.Sleep(delay)
		done, err := c.migrateConfig()
		if err != nil {
			log.Printf("config migration: the saved passwords stay as they were saved, not hashed: %v", err)
			return
		}
		if done {
			return
		}
	}
}

// migrateConfig saves the config again, its passwords hashed, when it still
// holds passwords saved before hashes; done is false when the lifecycle lock
// was busy (start, restart, update, container up run). It reads the config
// again under the lock: a command that ran meanwhile may have saved it. A
// side whose password cannot be read leaves the config as it is: saving would
// drop that password, and start --fresh sets a new one.
func (c *cli) migrateConfig() (done bool, err error) {
	unlock, err := c.holdLifecycleLock()
	if errors.Is(err, errUpdateRunning) {
		return false, nil
	}
	if err != nil {
		return true, err
	}
	defer unlock()
	saved, err := c.loadConfig()
	if err != nil || saved == nil || !saved.hasLegacyPassword() || saved.passwordUnreadable() {
		return true, err
	}
	if err := c.saveConfig(*saved); err != nil {
		return true, err
	}
	log.Printf("config migration: the saved passwords are now kept as hashes only")
	return true, nil
}
