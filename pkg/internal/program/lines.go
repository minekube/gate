package program

import "bytes"

// LineLimit is far more than a program writes in one line. Whatever is longer gets
// cut, but it is always read to its end: a child whose pipe is full stands still.
const LineLimit = 64 << 10

// Lines is a writer for the output of a program that hands on each line.
type Lines struct {
	Line func(string)
	rest []byte
}

func (l *Lines) Write(data []byte) (int, error) {
	length := len(data)
	for {
		line, rest, complete := bytes.Cut(data, []byte{'\n'})
		l.rest = append(l.rest, line[:min(len(line), LineLimit-len(l.rest))]...)
		if !complete {
			return length, nil
		}
		l.Flush()
		data = rest
	}
}

// Flush hands on the last line, also if it has no end.
func (l *Lines) Flush() {
	line := string(bytes.TrimRight(l.rest, "\r"))
	l.rest = l.rest[:0]
	if line != "" {
		l.Line(line)
	}
}
