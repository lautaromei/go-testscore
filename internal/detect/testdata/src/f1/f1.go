package f1

import "errors"

func Do() error { return errors.New("boom") }

func Value() string { return "ok" }
