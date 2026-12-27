package apptheme

import "bytes"

var byteOrderMark = []byte("\xef\xbb\xbf")

func PlainJSON(data []byte) []byte {
	return dropTrailingCommas(dropComments(bytes.TrimPrefix(data, byteOrderMark)))
}

func dropComments(data []byte) []byte {
	out := make([]byte, 0, len(data))

	for index := 0; index < len(data); {
		switch {
		case data[index] == '"':
			end := stringEnd(data, index)
			out = append(out, data[index:end]...)
			index = end
		case bytes.HasPrefix(data[index:], []byte("//")):
			index = lineEnd(data, index)
		case bytes.HasPrefix(data[index:], []byte("/*")):
			index = blockEnd(data, index+2)
			out = append(out, ' ')
		default:
			out = append(out, data[index])
			index++
		}
	}

	return out
}

func dropTrailingCommas(data []byte) []byte {
	out := make([]byte, 0, len(data))

	for index := 0; index < len(data); {
		if data[index] == '"' {
			end := stringEnd(data, index)
			out = append(out, data[index:end]...)
			index = end
			continue
		}

		if data[index] != ',' || !closes(data[index+1:]) {
			out = append(out, data[index])
		}

		index++
	}

	return out
}

func closes(rest []byte) bool {
	rest = bytes.TrimLeft(rest, " \t\r\n")
	return len(rest) > 0 && (rest[0] == '}' || rest[0] == ']')
}

func stringEnd(data []byte, start int) int {
	for index := start + 1; index < len(data); index++ {
		switch data[index] {
		case '\\':
			index++
		case '"':
			return index + 1
		}
	}

	return len(data)
}

func lineEnd(data []byte, start int) int {
	if length := bytes.IndexByte(data[start:], '\n'); length >= 0 {
		return start + length
	}

	return len(data)
}

func blockEnd(data []byte, start int) int {
	if length := bytes.Index(data[start:], []byte("*/")); length >= 0 {
		return start + length + 2
	}

	return len(data)
}
