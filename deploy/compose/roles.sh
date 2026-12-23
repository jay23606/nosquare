#!/bin/sh
# Runs once, when the database is created: one role owns the tables, the server gets another one without that right.
set -eu
psql -v ON_ERROR_STOP=1 -v owner="$OWNER_PASSWORD" -v server="$SERVER_PASSWORD" -U postgres <<'SQL'
create role nosquare login password :'owner';
create role nosquare_server login password :'server';
create database nosquare owner nosquare;
SQL
# the health check signs in on 127.0.0.1, which the image trusts
