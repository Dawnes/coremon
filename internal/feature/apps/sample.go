package apps

// Sample system for the tests and development builds; a release does not use it.

func fakeSystem() *System {
	return &System{
		Active:  map[string]bool{"apache2.service": true, "ssh.service": true, "mariadb.service": true, "php8.2-fpm.service": false},
		Enabled: map[string]bool{"apache2.service": true, "ssh.service": true, "mariadb.service": false},
		Ports: map[string][]Port{
			"apache2.service": {{Port: 80, Proto: "tcp", Addr: "0.0.0.0"}, {Port: 443, Proto: "tcp", Addr: "0.0.0.0"}, {Port: 80, Proto: "tcp", Addr: "::"}},
			"ssh.service":     {{Port: 22, Proto: "tcp", Addr: "0.0.0.0"}},
			"mariadb.service": {{Port: 3306, Proto: "tcp", Local: true, Addr: "127.0.0.1"}},
		},
	}
}

const fakeStatus = `Package: apache2
Status: install ok installed
Version: 2.4.62-1~deb12u2

Package: php8.2-cli
Status: install ok installed
Version: 8.2.26-1~deb12u1

Package: php7.4-cli
Status: install ok installed
Version: 7.4.33-1+deb11u5

Package: python3.11
Status: install ok installed
Version: 3.11.2-6+deb12u4

Package: openssh-server
Status: install ok installed
Source: openssh
Version: 1:9.2p1-2+deb12u3

Package: libssl3
Status: install ok installed
Source: openssl
Version: 3.0.15-1~deb12u1

Package: mariadb-server
Status: install ok installed
Source: mariadb
Version: 1:10.11.6-0+deb12u1

Package: nginx
Status: deinstall ok config-files
Version: 1.22.1-9
`
