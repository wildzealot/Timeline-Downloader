//go:build !windows

package main

import "time"

func claim(path string) (func(), error)      { return nil, errSchedule }
func createSchedule(string, time.Time) error { return errSchedule }
func removeSchedule(string) error            { return errSchedule }
