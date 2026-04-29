.PHONY: build install clean

build:
	go build -o project-board .

install:
	go install .

clean:
	rm -f project-board
