package epl

import (
	"fmt"
	"time"
)

// formElementMenuDataType is the special "control type" marking a menu.
const formElementMenuDataType = 65539

// parseResourceSection decodes 程序资源段: forms first, then constants.
func parseResourceSection(r *reader) (*ResourceSection, error) {
	rs := &ResourceSection{}
	forms, err := parseForms(r)
	if err != nil {
		return nil, err
	}
	rs.Forms = forms
	constants, err := parseConstants(r)
	if err != nil {
		return nil, err
	}
	rs.Constants = constants
	return rs, nil
}

func parseForms(r *reader) ([]Form, error) {
	var forms []Form
	r.blocksWithIDAndMemoryAddress(func(id int32, memoryAddress int32) {
		f := Form{Id: int(id), MemoryAddr: memoryAddress}
		f.IdHex = fmt.Sprintf("0x%08X", uint32(id))
		f.UnknownBeforeClass = r.i32()
		f.Class = mustI32(r)
		if f.Class != 0 {
			f.ClassHex = fmt.Sprintf("0x%08X", uint32(f.Class))
		}
		f.Name = r.stringWithLengthPrefix()
		f.Comment = r.stringWithLengthPrefix()
		f.Elements = parseFormElements(r)
		forms = append(forms, f)
	})
	return forms, nil
}

func parseFormElements(r *reader) []FormElement {
	var elements []FormElement
	r.blocksWithIDAndOffset(func(id int32, er *reader) {
		e := FormElement{Id: int(id), DataType: mustI32(er)}
		e.IdHex = fmt.Sprintf("0x%08X", uint32(id))
		if e.DataType == formElementMenuDataType {
			e.Kind = "菜单"
			parseMenuElement(er, &e)
		} else {
			e.Kind = "控件"
			parseControlElement(er, &e)
		}
		elements = append(elements, e)
	})
	return elements
}

// parseControlElement decodes a form control payload (after the data type).
func parseControlElement(r *reader, e *FormElement) {
	r.skip(20) // unknown, normally zero
	e.Name = r.cString()
	e.Comment = r.cString()
	e.CWndAddress = r.i32()
	e.Left = r.i32()
	e.Top = r.i32()
	e.Width = r.i32()
	e.Height = r.i32()
	r.i32() // unknown before parent
	e.Parent = mustI32(r)
	count := mustI32(r)
	if count < 0 {
		r.fail("negative children count %d", count)
	}
	e.Children = make([]int, count)
	for i := range e.Children {
		e.Children[i] = mustI32(r)
	}
	r.bytesWithLengthPrefix() // cursor, unused
	r.cString()               // tag
	r.i32()                   // unknown before visible
	showStatus := r.i32()
	e.Visible = showStatus&0x1 != 0
	e.Disable = showStatus&0x2 != 0
	e.TabStop = showStatus&0x4 != 0
	e.Locked = showStatus&0x10 != 0
	if extra := showStatus & ^int32(0x17); extra != 0 {
		// Unknown flag bits are recorded as a warning instead of aborting.
		e.Comment = appendComment(e.Comment, fmt.Sprintf("未知显示标志 0x%X", extra))
	}
	e.TabIndex = r.i32()
	eventCount := mustI32(r)
	if eventCount < 0 {
		r.fail("negative event count %d", eventCount)
	}
	for i := 0; i < eventCount; i++ {
		e.Events = append(e.Events, EventBinding{Index: mustI32(r), MethodID: mustI32(r)})
	}
	r.skip(20) // unknown before extension data, normally zero
	if r.remaining() > 0 {
		e.ExtensionData = r.all()
		e.ExtensionDataSize = len(e.ExtensionData)
	}
}

// parseMenuElement decodes a form menu payload (after the data type).
func parseMenuElement(r *reader, e *FormElement) {
	r.skip(20) // unknown, normally zero
	e.Name = r.cString()
	// The layout has a "comment" slot but menus do not use it.
	_ = r.cString()
	e.HotKey = r.i32()
	e.Level = r.i32()
	showStatus := r.i32()
	e.Visible = showStatus&0x1 == 0
	e.Disable = showStatus&0x2 != 0
	e.Selected = showStatus&0x4 != 0
	e.Text = r.cString()
	e.ClickEvent = mustI32(r)
	if r.remaining() > 0 {
		e.ExtensionData = r.all()
		e.ExtensionDataSize = len(e.ExtensionData)
	}
}

func parseConstants(r *reader) ([]Constant, error) {
	var constants []Constant
	r.blocksWithIDAndOffset(func(id int32, er *reader) {
		c := Constant{Id: int(id)}
		c.IdHex = fmt.Sprintf("0x%08X", uint32(id))
		c.Flags = int(mustI16(er))
		c.Unexamined = c.Flags&0x1 != 0
		c.Public = c.Flags&0x2 != 0
		c.Hidden = c.Flags&0x4 != 0
		c.LongText = c.Flags&0x10 != 0
		c.Name = er.cString()
		c.Comment = er.cString()
		switch uint32(id) >> 28 {
		case 1: // 常量
			switch t := er.u8(); t {
			case 22:
				c.Kind = ConstantNone
				c.Value = nil
			case 23:
				c.Kind = ConstantNumber
				v := er.f64()
				c.Value = v
				c.Text = trimFloat(v)
			case 24:
				c.Kind = ConstantBool
				v := er.i32() != 0
				c.Value = v
				if v {
					c.Text = "真"
				} else {
					c.Text = "假"
				}
			case 25:
				c.Kind = ConstantDate
				oa := er.f64()
				tv := oaDateToTime(oa)
				c.Value = tv.Format("2006-01-02 15:04:05")
				c.Text = fmt.Sprintf("[%s]", tv.Format("2006年01月02日15时04分05秒"))
			case 26:
				c.Kind = ConstantText
				c.Value = er.bstr()
				c.Text, _ = c.Value.(string)
			default:
				er.fail("unknown constant value type %d", t)
			}
		case 2: // 图片
			c.Kind = ConstantImage
			c.Bytes = er.bytesWithLengthPrefix()
			c.Size = len(c.Bytes)
			c.Value = nil
		case 3: // 声音
			c.Kind = ConstantSound
			c.Bytes = er.bytesWithLengthPrefix()
			c.Size = len(c.Bytes)
			c.Value = nil
		default:
			er.fail("unknown constant id type 0x%08X", uint32(id))
		}
		constants = append(constants, c)
	})
	return constants, nil
}

// oaDateToTime converts an OLE Automation date (days since 1899-12-30) to time.
func oaDateToTime(oa float64) time.Time {
	// The base is 1899-12-30 00:00:00 UTC for the OLE Automation epoch.
	const baseUnix = -2209161600 // 1899-12-30T00:00:00Z
	secs := oa * 86400
	return time.Unix(baseUnix+int64(secs), int64((secs-float64(int64(secs)))*1e9)).UTC()
}

func trimFloat(v float64) string {
	if v == float64(int64(v)) {
		return fmt.Sprintf("%d", int64(v))
	}
	return fmt.Sprintf("%g", v)
}

func appendComment(existing, extra string) string {
	if existing == "" {
		return extra
	}
	return existing + "；" + extra
}

// Small helpers that make the decoding code read closer to the reference
// implementation. They panic through reader.fail on truncated data.
func mustI32(r *reader) int   { return int(r.i32()) }
func mustI16(r *reader) int16 { return r.i16() }
