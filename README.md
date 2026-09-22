# Cabrito

http://cabrito.ca.devknows.com:8080/api/live/playlist.m3u8
http://cabrito.ca.devknows.com:8080/api/live/xmltv.xml

## Install
1. Install Postgres
2. Install Atlas Go
3. Install Cabrito
4. Add config.json

## Install Bare Metal

### Dependencies

```shell
ssh cabrito@cabrito.ca.devknows.com
su root

apt update
apt upgrade -y

# POSTGRESQL

apt install -y postgresql
systemctl status postgresql
systemctl enable postgresql

su - postgres -c psql
# CREATE DATABASE cabrito_db;
# CREATE USER cabrito_db_user WITH ENCRYPTED PASSWORD 'cabrito_db_user';
# GRANT ALL PRIVILEGES ON DATABASE cabrito_db_user TO cabrito_db_user;

nano /etc/postgresql/17/main/postgresql.conf
# listen_addresses = '*'

nano /etc/postgresql/17/main/pg_hba.conf
# TYPE    DATABASE    USER        ADDRESS         METHOD
# host    cabrito_db  all         10.1.1.0/24     scram-sha-256
# host    cabrito_db  all         10.1.2.0/24     scram-sha-256

systemctl restart postgresql
```

### App