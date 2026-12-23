package app

import (
	"panessh/internal/term/vt"
	"panessh/locales"
)

func outputEncodingLabel(m locales.Messages, encoding vt.OutputEncoding) string {
	switch encoding {
	case vt.EncodingUTF8:
		return m.OutputEncodingUTF8()
	case vt.EncodingGB2312:
		return m.OutputEncodingGB2312()
	case vt.EncodingGBK:
		return m.OutputEncodingGBKLabel()
	case vt.EncodingGB18030:
		return m.OutputEncodingGB18030()
	case vt.EncodingBig5:
		return m.OutputEncodingBig5()
	case vt.EncodingShiftJIS:
		return m.OutputEncodingShiftJIS()
	case vt.EncodingEUCJP:
		return m.OutputEncodingEUCJP()
	case vt.EncodingEUCKR:
		return m.OutputEncodingEUCKR()
	case vt.EncodingWindows1252:
		return m.OutputEncodingWindows1252()
	case vt.EncodingWindows1250:
		return m.OutputEncodingWindows1250()
	case vt.EncodingISO8859_1:
		return m.OutputEncodingISO88591()
	case vt.EncodingISO8859_2:
		return m.OutputEncodingISO88592()
	case vt.EncodingISO8859_15:
		return m.OutputEncodingISO885915()
	case vt.EncodingWindows1251:
		return m.OutputEncodingWindows1251()
	case vt.EncodingKOI8R:
		return m.OutputEncodingKOI8R()
	case vt.EncodingKOI8U:
		return m.OutputEncodingKOI8U()
	case vt.EncodingISO8859_5:
		return m.OutputEncodingISO88595()
	case vt.EncodingCP437:
		return m.OutputEncodingCP437()
	case vt.EncodingCP850:
		return m.OutputEncodingCP850()
	case vt.EncodingCP866:
		return m.OutputEncodingCP866()
	default:
		panic("unknown output encoding: " + string(encoding))
	}
}
