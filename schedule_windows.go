package main

import (
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	"golang.org/x/sys/windows"
)

func claim(path string) (func(), error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_ALWAYS, windows.FILE_ATTRIBUTE_NORMAL|windows.FILE_FLAG_DELETE_ON_CLOSE, 0)
	if err != nil {
		return nil, errors.New("an update is running. Wait for it to finish or stop the schedule")
	}
	return func() { windows.CloseHandle(handle) }, nil
}

// A daily trigger is tied to this user's interactive Windows session. Never
// accept a command, credentials or a Windows principal from the UI.
func taskDefinition(id string, at time.Time) (string, error) {
	if !validSchedule(id) {
		return "", errSchedule
	}
	exe, err := os.Executable()
	if err != nil || strings.Contains(exe, "%") {
		return "", errors.New("use a stable installation path without environment variables")
	}
	principal, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return "", err
	}
	var path strings.Builder
	if err = xml.EscapeText(&path, []byte(exe)); err != nil {
		return "", err
	}
	return fmt.Sprintf(`<Task version="1.3" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
    <RegistrationInfo><Description>Timeline Downloader daily update for an encrypted case. Manage in Investigations.</Description></RegistrationInfo>
    <Triggers><CalendarTrigger><Repetition><Interval>PT15M</Interval><Duration>P1D</Duration><StopAtDurationEnd>false</StopAtDurationEnd></Repetition><StartBoundary>%s</StartBoundary><ScheduleByDay><DaysInterval>1</DaysInterval></ScheduleByDay></CalendarTrigger></Triggers>
    <Principals><Principal id="Analyst"><UserId>%s</UserId><LogonType>InteractiveToken</LogonType><RunLevel>LeastPrivilege</RunLevel></Principal></Principals>
    <Settings><MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy><DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries><StopIfGoingOnBatteries>false</StopIfGoingOnBatteries><StartWhenAvailable>true</StartWhenAvailable><Hidden>false</Hidden><ExecutionTimeLimit>PT3H</ExecutionTimeLimit></Settings>
    <Actions Context="Analyst"><Exec><Command>%s</Command><Arguments>--daily %s</Arguments></Exec></Actions>
</Task>`, at.Format("2006-01-02T15:04:05"), principal.User.Sid.String(), path.String(), id), nil
}

func scheduler(fn func(*ole.IDispatch, *ole.IDispatch) error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if e := ole.CoInitializeEx(0, ole.COINIT_MULTITHREADED); e != nil {
		var code *ole.OleError
		if !errors.As(e, &code) || code.Code() != 1 {
			return e
		}
	}
	defer ole.CoUninitialize()
	obj, err := oleutil.CreateObject("Schedule.Service")
	if err != nil {
		return err
	}
	defer obj.Release()
	service, err := obj.QueryInterface(ole.IID_IDispatch)
	if err != nil {
		return err
	}
	defer service.Release()
	connected, err := oleutil.CallMethod(service, "Connect")
	if err != nil {
		return err
	}
	defer connected.Clear()
	root, err := oleutil.CallMethod(service, "GetFolder", "\\")
	if err != nil {
		return err
	}
	defer root.Clear()
	return fn(service, root.ToIDispatch())
}

func createSchedule(id string, first time.Time) error {
	definition, err := taskDefinition(id, first)
	if err != nil {
		return err
	}
	return registerDailyTask(id, definition)
}

func registerDailyTask(id, definition string) error {
	if !validSchedule(id) {
		return errSchedule
	}
	return scheduler(func(_ *ole.IDispatch, folder *ole.IDispatch) error {
		// TASK_CREATE only. Never replace an existing task with the same name.
		task, err := oleutil.CallMethod(folder, "RegisterTask", taskName(id), definition, 2, nil, nil, 3, nil)
		if err == nil {
			task.Clear()
		}
		return err
	})
}

// The automation interface can wrap a missing task in DISP_E_EXCEPTION.
// Permission errors and other scheduler failures still need review.
func taskNotFound(err error) bool {
	const (
		missing   = 0x80070002 // HRESULT_FROM_WIN32(ERROR_FILE_NOT_FOUND)
		exception = 0x80020009 // DISP_E_EXCEPTION
	)
	var failure *ole.OleError
	if !errors.As(err, &failure) {
		return false
	}
	if uint32(failure.Code()) == missing {
		return true
	}
	var detail interface{ SCODE() uint32 }
	return uint32(failure.Code()) == exception && errors.As(failure.SubError(), &detail) && detail.SCODE() == missing
}

func removeSchedule(id string) error {
	if !validSchedule(id) {
		return errSchedule
	}
	return scheduler(func(_ *ole.IDispatch, folder *ole.IDispatch) error {
		task, err := oleutil.CallMethod(folder, "GetTask", taskName(id))
		if err != nil {
			if taskNotFound(err) {
				return nil
			}
			return err
		}
		defer task.Clear()
		value, err := oleutil.GetProperty(task.ToIDispatch(), "Xml")
		if err != nil {
			return err
		}
		defer value.Clear()
		var registered struct {
			Args []string `xml:"Actions>Exec>Arguments"`
		}
		body := value.ToString()
		begin := strings.Index(body, "<Task ")
		if begin < 0 || xml.Unmarshal([]byte(body[begin:]), &registered) != nil || len(registered.Args) != 1 || registered.Args[0] != "--daily "+id {
			return errors.New("the Windows task has changed. Check Task Scheduler")
		}
		response, err := oleutil.CallMethod(folder, "DeleteTask", taskName(id), 0)
		if err == nil {
			response.Clear()
		} else if taskNotFound(err) {
			return nil
		}
		return err
	})
}
