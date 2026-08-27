// xbogus.go —— 抖音 X-Bogus 签名算法的纯 Go 实现（零外部依赖）。
//
// 逆向自 DLWangSan/douyin_parse（Apache 2.0，源自 Evil0ctal/Douyin_TikTok_Download_API）。
// 抖音 Web API（如 aweme/v1/web/aweme/detail/）要求请求携带合法 X-Bogus 签名，
// 否则会被反爬拦截。该算法为 MD5 + RC4 + 自定义 Base64 风格编码，无任何 CGO / 第三方库。
//
// 与 Python 版本逐字节对齐，可经 xbogus_test.go 对拍验证。
package main

import (
	"crypto/md5"
	"encoding/base64"
	"time"
)

// xbCharset 是 X-Bogus 输出用的自定义字符集（与 Python _charset 一致）。
const xbCharset = "Dkdpgh4ZKsQB80/Mfvw36XI1R25-WUAlEi7NLboqYTOPuzmFjJnryx9HVGcaStCe="

// xbHex 把字节切片转成小写十六进制字符串。
func xbHex(b []byte) string {
	const h = "0123456789abcdef"
	out := make([]byte, len(b)*2)
	for i, v := range b {
		out[i*2] = h[v>>4]
		out[i*2+1] = h[v&0x0f]
	}
	return string(out)
}

// xbMd5OfStr 等价于 Python 的 _md5(str)：对 [ord(c) for c in s] 求 MD5。
func xbMd5OfStr(s string) string {
	b := make([]byte, len(s))
	for i, c := range s {
		b[i] = byte(c)
	}
	sum := md5.Sum(b)
	return xbHex(sum[:])
}

// xbMd5OfBytes 等价于 Python 的 _md5(list)：对字节切片求 MD5。
func xbMd5OfBytes(b []byte) string {
	sum := md5.Sum(b)
	return xbHex(sum[:])
}

// xbHexToBytes 等价于 Python 的 _md5_str_to_array：把 32 位十六进制串按每 2 位解析为 1 字节。
func xbHexToBytes(hexstr string) []byte {
	out := make([]byte, 0, len(hexstr)/2)
	for i := 0; i+1 < len(hexstr); i += 2 {
		out = append(out, byte(hexVal(hexstr[i])<<4|hexVal(hexstr[i+1])))
	}
	return out
}

func hexVal(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	}
	return 0
}

// xbMd5Encrypt 等价于 Python 的 _md5_encrypt：双重 MD5 后转字节数组。
func xbMd5Encrypt(urlPath string) []byte {
	first := xbMd5OfStr(urlPath)
	arr := xbHexToBytes(first)
	second := xbMd5OfBytes(arr)
	return xbHexToBytes(second)
}

// xbRc4 等价于 Python 的 _rc4_encrypt（标准 RC4，密钥/数据均为字节切片）。
func xbRc4(key, data []byte) []byte {
	S := make([]byte, 256)
	for i := range S {
		S[i] = byte(i)
	}
	j := 0
	for i := 0; i < 256; i++ {
		j = (j + int(S[i]) + int(key[i%len(key)])) % 256
		S[i], S[j] = S[j], S[i]
	}
	out := make([]byte, len(data))
	i, j := 0, 0
	for k, bv := range data {
		i = (i + 1) % 256
		j = (j + int(S[i])) % 256
		S[i], S[j] = S[j], S[i]
		out[k] = bv ^ S[(int(S[i])+int(S[j]))%256]
	}
	return out
}

// xbCalc 把 3 字节编码为一个 4 字符块（与 Python _calc 一致）。
func xbCalc(a1, a2, a3 byte) string {
	x := int(a1&255)<<16 | int(a2&255)<<8 | int(a3&255)
	return string(xbCharset[(x>>18)&63]) +
		string(xbCharset[(x>>12)&63]) +
		string(xbCharset[(x>>6)&63]) +
		string(xbCharset[x&63])
}

// xbogusSignAt 生成 X-Bogus 签名，nowSec 可固定（用于测试对拍）。
// 入参 paramStr 为 urlencode 后的查询串（含 aweme_id），
// 返回 "<paramStr>&X-Bogus=<sig>"，可直接拼到 API URL 的 ? 之后。
func xbogusSignAt(paramStr, uaStr string, nowSec int64) string {
	uaKey := []byte{0x00, 0x01, 0x0c}
	rc4Enc := xbRc4(uaKey, []byte(uaStr))
	b64 := base64.StdEncoding.EncodeToString(rc4Enc)
	array1 := xbHexToBytes(xbMd5OfStr(b64))

	// array2 对应 Python 中 _md5(_md5_str_to_array("d41d8cd98f00b204e9800998ecf8427e"))
	// （即空串 MD5 的字节数组再求一次 MD5）。
	emptyMd5 := "d41d8cd98f00b204e9800998ecf8427e"
	array2 := xbHexToBytes(xbMd5OfBytes(xbHexToBytes(emptyMd5)))

	urlPathArr := xbMd5Encrypt(paramStr)

	timer := nowSec
	ct := 536919696
	newArray := []int{
		64, 0, 1, 12,
		int(urlPathArr[14]), int(urlPathArr[15]),
		int(array2[14]), int(array2[15]),
		int(array1[14]), int(array1[15]),
		int((timer >> 24) & 255), int((timer >> 16) & 255), int((timer >> 8) & 255), int(timer & 255),
		int((ct >> 24) & 255), int((ct >> 16) & 255), int((ct >> 8) & 255), int(ct & 255),
	}
	// 异或校验（Python 中浮点 0.00390625 会被 int() 化为 0，这里直接存 0 等价）。
	xor := newArray[0]
	for i := 1; i < len(newArray); i++ {
		xor ^= newArray[i]
	}
	newArray = append(newArray, xor)

	// 拆奇偶位：array3 取偶索引，array4 取奇索引，merge = array3 + array4。
	arr3 := make([]int, 0, 10)
	arr4 := make([]int, 0, 9)
	for idx, v := range newArray {
		if idx%2 == 0 {
			arr3 = append(arr3, v)
		} else {
			arr4 = append(arr4, v)
		}
	}
	merge := append(append([]int{}, arr3...), arr4...)

	// 按 Python _encoding_conversion 的参数顺序映射到 y 字节数组。
	a := merge[0]
	b := merge[1]
	c := merge[2]
	e := merge[3]
	d := merge[4]
	t := merge[5]
	f := merge[6]
	r := merge[7]
	n := merge[8]
	o := merge[9]
	i2 := merge[10]
	und := merge[11]
	x := merge[12]
	u := merge[13]
	s := merge[14]
	l := merge[15]
	v := merge[16]
	h := merge[17]
	p := merge[18]
	y := []byte{
		byte(a), byte(int(i2)), byte(b), byte(und), byte(c), byte(x), byte(e), byte(u),
		byte(d), byte(s), byte(t), byte(l), byte(f), byte(v), byte(r), byte(h), byte(n), byte(p), byte(o),
	}

	// 前缀 chr(2)+chr(255) + RC4(0xff 密钥) 加密后的字节。
	garbled := xbRc4([]byte{0xff}, y)
	finalBytes := append([]byte{2, 255}, garbled...)
	xb := ""
	for k := 0; k+2 < len(finalBytes); k += 3 {
		xb += xbCalc(finalBytes[k], finalBytes[k+1], finalBytes[k+2])
	}
	return paramStr + "&X-Bogus=" + xb
}

// xbogusSign 用当前时间戳生成 X-Bogus 签名。
func xbogusSign(paramStr, uaStr string) string {
	return xbogusSignAt(paramStr, uaStr, time.Now().Unix())
}
