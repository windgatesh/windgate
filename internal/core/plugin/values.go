package plugin

import (
	"encoding/json"
	"errors"
	"math"
	"time"

	lua "github.com/yuin/gopher-lua"
)

const (
	maxDepth    = 32
	defaultDate = "%c"
)

var (
	errTooDeep     = errors.New("the table is nested too deeply")
	errUnsupported = errors.New("only text, numbers, booleans and tables can be saved")
)

var started = time.Now()

func osTime(state *lua.LState) int {
	state.Push(lua.LNumber(time.Now().Unix()))
	return 1
}

func osClock(state *lua.LState) int {
	state.Push(lua.LNumber(time.Since(started).Seconds()))
	return 1
}

var dateFields = map[byte]string{
	'Y': "2006", 'y': "06", 'm': "01", 'd': "02", 'H': "15", 'I': "03", 'M': "04", 'S': "05",
	'p': "PM", 'A': "Monday", 'a': "Mon", 'B': "January", 'b': "Jan", 'c': "Mon Jan  2 15:04:05 2006", 'x': "2006-01-02", 'X': "15:04:05",
}

func osDate(state *lua.LState) int {
	format := state.OptString(1, defaultDate)
	at := time.Now()

	if state.GetTop() > 1 {
		at = time.Unix(state.CheckInt64(2), 0)
	}

	out := make([]byte, 0, len(format))

	for index := 0; index < len(format); index++ {
		if format[index] != '%' || index+1 == len(format) {
			out = append(out, format[index])
			continue
		}

		index++
		layout, known := dateFields[format[index]]

		if !known {
			out = append(out, format[index])
			continue
		}

		out = at.AppendFormat(out, layout)
	}

	state.Push(lua.LString(out))
	return 1
}

func toLua(state *lua.LState, value any) lua.LValue {
	switch typed := value.(type) {
	case bool:
		return lua.LBool(typed)
	case float64:
		return lua.LNumber(typed)
	case string:
		return lua.LString(typed)
	case []any:
		list := state.CreateTable(len(typed), 0)

		for index, item := range typed {
			list.RawSetInt(index+1, toLua(state, item))
		}

		return list
	case map[string]any:
		table := state.CreateTable(0, len(typed))

		for key, item := range typed {
			table.RawSetString(key, toLua(state, item))
		}

		return table
	}

	return lua.LNil
}

func fromLua(value lua.LValue, depth int) (any, error) {
	if depth > maxDepth {
		return nil, errTooDeep
	}

	switch typed := value.(type) {
	case *lua.LNilType:
		return nil, nil
	case lua.LBool:
		return bool(typed), nil
	case lua.LString:
		return string(typed), nil
	case lua.LNumber:
		if math.IsNaN(float64(typed)) || math.IsInf(float64(typed), 0) {
			return nil, errUnsupported
		}

		return float64(typed), nil
	case *lua.LTable:
		return fromTable(typed, depth)
	}

	return nil, errUnsupported
}

func fromTable(table *lua.LTable, depth int) (any, error) {
	var failure error

	if count := table.Len(); count > 0 {
		list := make([]any, 0, count)

		for index := 1; index <= count; index++ {
			item, err := fromLua(table.RawGetInt(index), depth+1)

			if err != nil {
				return nil, err
			}

			list = append(list, item)
		}

		return list, nil
	}

	fields := map[string]any{}

	table.ForEach(func(key, value lua.LValue) {
		name, ok := key.(lua.LString)

		if !ok {
			failure = errUnsupported
			return
		}

		item, err := fromLua(value, depth+1)

		if err != nil {
			failure = err
			return
		}

		fields[string(name)] = item
	})

	return fields, failure
}

func jsonEncode(state *lua.LState) int {
	value, err := fromLua(state.CheckAny(1), 0)

	if err != nil {
		return failed(state, err)
	}

	data, err := json.Marshal(value)

	if err != nil {
		return failed(state, err)
	}

	state.Push(lua.LString(data))
	return 1
}

func jsonDecode(state *lua.LState) int {
	var value any

	if err := json.Unmarshal([]byte(state.CheckString(1)), &value); err != nil {
		return failed(state, err)
	}

	state.Push(toLua(state, value))
	return 1
}

func failed(state *lua.LState, err error) int {
	state.Push(lua.LNil)
	state.Push(lua.LString(err.Error()))
	return 2
}
