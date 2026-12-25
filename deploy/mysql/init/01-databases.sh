#!/bin/bash
# First-boot initializer for the WebAgent Console MySQL container.
# The official entrypoint creates MYSQL_DATABASE (webagent_console) and grants it
# to MYSQL_USER; this script adds the isolated demo business database.
set -e

mysql -uroot -p"${MYSQL_ROOT_PASSWORD}" <<-EOSQL
	CREATE DATABASE IF NOT EXISTS \`webagent_demo\` CHARACTER SET utf8mb4 COLLATE utf8mb4_general_ci;
	GRANT ALL PRIVILEGES ON \`webagent_demo\`.* TO '${MYSQL_USER}'@'%';
	FLUSH PRIVILEGES;
EOSQL
