#!/usr/bin/env -S bash

set -xueo pipefail

source ./token-from-file.sh

#echo $AUTH
#exit 

/usr/bin/time -v ./mcp-bench \
	-server $HOME/prj/mcp-stdio-wrapper/target/release/mcp_stdio_wrapper  \
	--url "https://localhost:3000/mcp/" \
	--auth "$AUTH" \
	--tls-cert cert.pem

exit 

	-log-file io.log \

	--log-file bench-wrapper-inout.log  \

	--log-level error \
	--log-file bench-wrapper.log
