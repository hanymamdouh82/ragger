package ui

import (
	"fmt"

	"github.com/hanymamdouh82/ragger/internal/store"
)

func PrintResults(results []store.SubjectResult, strategy Strategy) {

	if len(results) == 0 {
		fmt.Println("(no results)")
		return
	}

	switch strategy {
	case Detailed:
		printResultsDetailed(results)
	case Dense:
		printResultsDense(results)
	case Files:
		printResultsFilesOnly(results)
	default:
		printResultsDense(results)
	}
}
