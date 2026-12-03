package epl

import (
	"fmt"
	"math"
)

// parseError is panicked by reader on malformed input and recovered at the
// ParseBytes boundary. Panicking keeps the decoder code close to the C#
// reference implementation, which does not thread errors through every read.
type parseError struct {
	Msg string
	Off int // offset inside the section / stream where the read failed
}

func (e *parseError) Error() string {
	return fmt.Sprintf("%s (offset %d / 0x%X)", e.Msg, e.Off, e.Off)
}

// reader is a bounds-checked little-endian cursor over a byte slice.
type reader struct {
	data  []byte
	pos   int
	cs    *Charset
	where string // description of the enclosing structure, for error messages
}

func newReader(data []byte, cs *Charset) *reader {
	return &reader{data: data, cs: cs}
}

func (r *reader) fail(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	if r.where != "" {
		msg = r.where + ": " + msg
	}
	panic(&parseError{Msg: msg, Off: r.pos})
}

func (r *reader) need(n int) []byte {
	if n < 0 {
		r.fail("negative length %d", n)
	}
	if r.pos+n > len(r.data) || r.pos+n < r.pos {
		r.fail("unexpected end of data: need %d bytes, have %d", n, len(r.data)-r.pos)
	}
	b := r.data[r.pos : r.pos+n]
	r.pos += n
	return b
}

// remaining returns the number of unread bytes.
func (r *reader) remaining() int { return len(r.data) - r.pos }

// eof reports whether every byte has been consumed.
func (r *reader) eof() bool { return r.pos >= len(r.data) }

func (r *reader) u8() byte {
	return r.need(1)[0]
}

func (r *reader) u16() uint16 {
	b := r.need(2)
	return uint16(b[0]) | uint16(b[1])<<8
}

func (r *reader) i16() int16 { return int16(r.u16()) }

func (r *reader) u32() uint32 {
	b := r.need(4)
	return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24
}

func (r *reader) i32() int32 { return int32(r.u32()) }

func (r *reader) i64() int64 {
	b := r.need(8)
	var v uint64
	for i := 7; i >= 0; i-- {
		v = v<<8 | uint64(b[i])
	}
	return int64(v)
}

func (r *reader) f64() float64 { return math.Float64frombits(uint64(r.i64())) }

func (r *reader) skip(n int) { r.need(n) }

// bytes returns n bytes. The returned slice must not be modified.
func (r *reader) bytes(n int) []byte { return r.need(n) }

// all returns every remaining byte and consumes them.
func (r *reader) all() []byte {
	b := r.data[r.pos:]
	r.pos = len(r.data)
	return b
}

// sub returns a reader over the next n bytes and advances the parent.
func (r *reader) sub(n int) *reader {
	b := r.need(n)
	child := &reader{data: b, cs: r.cs, where: r.where}
	return child
}

// cutAtNUL truncates a byte slice at its first zero byte.
func cutAtNUL(b []byte) []byte {
	for i, c := range b {
		if c == 0 {
			return b[:i]
		}
	}
	return b
}

// fixedString reads a fixed-length, NUL-terminated text field.
func (r *reader) fixedString(n int) string {
	return r.cs.Decode(cutAtNUL(r.need(n)))
}

// stringWithLengthPrefix reads an int32 byte length followed by text bytes.
func (r *reader) stringWithLengthPrefix() string {
	n := r.i32()
	if n < 0 {
		r.fail("negative string length %d", n)
	}
	return r.cs.Decode(cutAtNUL(r.bytes(int(n))))
}

// cString reads a NUL-terminated text field.
func (r *reader) cString() string {
	start := r.pos
	for {
		if r.pos >= len(r.data) {
			r.fail("unterminated C string")
		}
		if r.data[r.pos] == 0 {
			s := r.cs.Decode(r.data[start:r.pos])
			r.pos++ // consume NUL
			return s
		}
		r.pos++
	}
}

// bstr reads a BSTR: int32 length including the terminator, bytes, then NUL.
// A zero length means the empty string.
func (r *reader) bstr() string {
	n := r.i32()
	if n < 0 {
		r.fail("negative BSTR length %d", n)
	}
	if n == 0 {
		return ""
	}
	b := r.bytes(int(n))
	if len(b) > 0 && b[len(b)-1] == 0 {
		b = b[:len(b)-1]
	}
	return r.cs.Decode(cutAtNUL(b))
}

// bytesWithLengthPrefix reads int32 byte length followed by raw bytes.
func (r *reader) bytesWithLengthPrefix() []byte {
	n := r.i32()
	if n < 0 {
		r.fail("negative byte-string length %d", n)
	}
	if n == 0 {
		return nil
	}
	return r.bytes(int(n))
}

func (r *reader) int32sWithFixedLength(n int) []int32 {
	if n < 0 {
		r.fail("negative count %d", n)
	}
	out := make([]int32, n)
	for i := range out {
		out[i] = r.i32()
	}
	return out
}

// int32sWithByteSizePrefix reads a byte-size-prefixed array of int32.
func (r *reader) int32sWithByteSizePrefix() []int32 {
	n := r.i32()
	if n < 0 || n%4 != 0 {
		r.fail("invalid int32 array byte size %d", n)
	}
	return r.int32sWithFixedLength(int(n / 4))
}

// int16sWithByteSizePrefix reads a byte-size-prefixed array of int16.
func (r *reader) int16sWithByteSizePrefix() []int16 {
	n := r.i32()
	if n < 0 || n%2 != 0 {
		r.fail("invalid int16 array byte size %d", n)
	}
	out := make([]int16, int(n/2))
	for i := range out {
		out[i] = r.i16()
	}
	return out
}

// mfcCount reads an MFC style count: uint16, or 0xFFFF followed by int32.
func (r *reader) mfcCount() int {
	n := r.u16()
	if n != 0xFFFF {
		return int(n)
	}
	v := r.i32()
	if v < 0 {
		r.fail("negative MFC count %d", v)
	}
	return int(v)
}

// stringsWithMfcCount reads MFC-count-prefixed length-prefixed strings.
func (r *reader) stringsWithMfcCount() []string {
	n := r.mfcCount()
	out := make([]string, n)
	for i := range out {
		out[i] = r.stringWithLengthPrefix()
	}
	return out
}

// blockHeader is one element of a "blocks with id and offset" array.
type blockHeader struct {
	id     int32
	offset int32
}

// blocksWithIDAndOffset reads the compressed array layout used by methods,
// variables, constants, form elements and dependencies:
//
//	int32 count; int32 byteSize; int32 ids[count]; int32 offsets[count];
//	then, at start+offsets[i]: int32 elementSize; byte payload[elementSize]
//
// The callback receives the element id and a reader limited to its payload.
func (r *reader) blocksWithIDAndOffset(parse func(id int32, element *reader)) {
	count := r.i32()
	byteSize := r.i32()
	if count < 0 || byteSize < 0 {
		r.fail("invalid block array (count=%d, size=%d)", count, byteSize)
	}
	end := r.pos + int(byteSize)
	if end > len(r.data) || end < r.pos {
		r.fail("block array size %d overflows section", byteSize)
	}
	headers := make([]blockHeader, count)
	ids := r.int32sWithFixedLength(int(count))
	offsets := r.int32sWithFixedLength(int(count))
	for i := range headers {
		headers[i] = blockHeader{id: ids[i], offset: offsets[i]}
	}
	start := r.pos
	for _, h := range headers {
		if h.offset < 0 {
			r.fail("negative block offset %d", h.offset)
		}
		pos := start + int(h.offset)
		if pos < start || pos+4 > end {
			r.fail("block offset %d out of range", h.offset)
		}
		r.pos = pos
		elementSize := r.i32()
		if elementSize < 0 || r.pos+int(elementSize) > end {
			r.fail("block size %d out of range", elementSize)
		}
		element := &reader{data: r.data[r.pos : r.pos+int(elementSize)], cs: r.cs, where: r.where}
		r.pos += int(elementSize)
		parse(h.id, element)
	}
	r.pos = end
}

// blocksWithIDAndMemoryAddress reads the uncompressed array layout used by
// classes, methods, structs, DLL declarations and forms:
//
//	int32 headerSize (= count*8); int32 ids[count]; int32 memoryAddresses[count];
//	then the payloads follow one another in order.
//
// The callback parses the payload from the main reader.
func (r *reader) blocksWithIDAndMemoryAddress(parse func(id int32, memoryAddress int32)) {
	headerSize := r.i32()
	if headerSize < 0 || headerSize%8 != 0 {
		r.fail("invalid block header size %d", headerSize)
	}
	count := headerSize / 8
	ids := r.int32sWithFixedLength(int(count))
	addrs := r.int32sWithFixedLength(int(count))
	for i := int32(0); i < count; i++ {
		parse(ids[i], addrs[i])
	}
}
