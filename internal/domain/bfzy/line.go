package bfzy

import "strconv"

func IsLineHost(host string) bool {
	if host == "bfzy.tv" {
		return true
	}
	for i := 1; i <= 10; i++ {
		if host == "bfzy"+strconv.Itoa(i)+".tv" {
			return true
		}
	}
	return false
}
