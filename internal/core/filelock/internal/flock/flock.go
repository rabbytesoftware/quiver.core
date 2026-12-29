package flock

import "os"

func Try(
	file *os.File,
) (bool, error) {
	return try(file)
}
