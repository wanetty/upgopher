package server

import (
	"fmt"
	"net"
	"net/http"
	"strings"
)

// Version 4-L, byte mode, one Reed-Solomon block, mask 0.
const side = 33

type matrix [side][side]bool

func multiply(a, b byte) byte {
	var result byte
	for b != 0 {
		if b&1 != 0 {
			result ^= a
		}
		high := a & 128
		a <<= 1
		if high != 0 {
			a ^= 0x1d
		}
		b >>= 1
	}
	return result
}

func codewords(s string) [100]byte {
	var data [100]byte
	data[0] = 64 | byte(len(s)>>4)
	data[1] = byte(len(s) << 4)
	for i, b := range []byte(s) {
		data[i+1] |= b >> 4
		data[i+2] = b << 4
	}
	for i := len(s) + 2; i < 80; i++ {
		data[i] = []byte{236, 17}[(i-len(s))%2]
	}
	var gen [21]byte
	gen[0] = 1
	root := byte(1)
	for i := 1; i <= 20; i++ {
		for j := i; j > 0; j-- {
			gen[j] ^= multiply(gen[j-1], root)
		}
		root = multiply(root, 2)
	}
	rem := data
	for i := 0; i < 80; i++ {
		factor := rem[i]
		for j, v := range gen {
			rem[i+j] ^= multiply(factor, v)
		}
	}
	copy(data[80:], rem[80:])
	return data
}

func qr(s string) matrix {
	var m, reserved matrix
	set := func(x, y int, b bool) {
		if x >= 0 && y >= 0 && x < side && y < side {
			m[y][x] = b
			reserved[y][x] = true
		}
	}
	for i := 0; i < side; i++ {
		set(i, 6, i%2 == 0)
		set(6, i, i%2 == 0)
	}
	for _, p := range [][2]int{{3, 3}, {29, 3}, {3, 29}, {26, 26}} {
		align := p[0] == 26
		for y := -4; y <= 4; y++ {
			for x := -4; x <= 4; x++ {
				d := x * x
				if y*y > d {
					d = y * y
				}
				if align {
					if d <= 4 {
						set(p[0]+x, p[1]+y, d != 1)
					}
				} else {
					set(p[0]+x, p[1]+y, d != 4 && d != 16)
				}
			}
		}
	}
	for i := 0; i < 15; i++ {
		bit := 0x77c4>>i&1 != 0
		switch {
		case i < 6:
			set(8, i, bit)
		case i < 8:
			set(8, i+1, bit)
		case i == 8:
			set(7, 8, bit)
		default:
			set(14-i, 8, bit)
		}
		if i < 8 {
			set(32-i, 8, bit)
		} else {
			set(8, 18+i, bit)
		}
	}
	set(8, 25, true)
	data := codewords(s)
	n := 0
	up := true
	for right := 32; right > 0; right -= 2 {
		if right == 6 {
			right--
		}
		for row := 0; row < side; row++ {
			y := row
			if up {
				y = 32 - row
			}
			for x := right; x >= right-1; x-- {
				if reserved[y][x] {
					continue
				}
				bit := n < 800 && data[n/8]>>(7-n%8)&1 != 0
				m[y][x] = bit != ((x+y)%2 == 0)
				n++
			}
		}
		up = !up
	}
	return m
}

func Addresses(host, port string, tls bool) []string {
	scheme := "http://"
	if tls {
		scheme = "https://"
	}
	url := func(h string) string { return scheme + net.JoinHostPort(h, port) + "/" }
	if host != "" && !net.ParseIP(host).IsUnspecified() {
		return []string{url(host)}
	}
	var urls []string
	addrs, _ := net.InterfaceAddrs()
	for _, addr := range addrs {
		ip, _, err := net.ParseCIDR(addr.String())
		if err == nil && ip.To4() != nil && ip.IsGlobalUnicast() {
			urls = append(urls, url(ip.String()))
		}
	}
	return append(urls, url("localhost"))
}

func TerminalQR(s string) string {
	if len(s) > 78 {
		return ""
	}
	m := qr(s)
	var out strings.Builder
	for y := -4; y < side+4; y += 2 {
		out.WriteString("\033[30;107m")
		for x := -4; x < side+4; x++ {
			i := 0
			if x >= 0 && x < side && y >= 0 && y < side {
				if m[y][x] {
					i++
				}
				if y+1 < side && m[y+1][x] {
					i += 2
				}
			}
			out.WriteRune([]rune(" ▀▄█")[i])
		}
		out.WriteString("\033[0m\n")
	}
	return out.String()
}

func connection(urls []string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<!doctype html><meta name="viewport" content="width=device-width"><title>Connect · Upgopher</title><body style="text-align:center;font:16px system-ui"><h1>Connect device</h1><p>Scan on the same network</p>`)
		for _, s := range urls {
			if len(s) > 78 {
				continue
			}
			fmt.Fprint(w, `<svg width="260" viewBox="-4 -4 41 41" shape-rendering="crispEdges"><path d="`)
			for y, row := range qr(s) {
				for x, dark := range row {
					if dark {
						fmt.Fprintf(w, "M%d %dh1v1h-1z", x, y)
					}
				}
			}
			fmt.Fprintf(w, `"/></svg><p>%s</p>`, s)
		}
	}
}
