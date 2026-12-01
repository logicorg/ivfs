@experiment(try)

package main

if input.providers.deutscheboerse.enabled {
	_components: "deutscheboerse-provider": {
		#name: "deutscheboerse-provider"
		#port: 8080
		#podSpec: {
			try {
				affinity: input.providers.deutscheboerse.affinity?
			}
			try {
				runtimeClassName: input.providers.deutscheboerse.runtimeClassName?
			}
		}
		#container: {
			imagePullPolicy: input.providers.deutscheboerse.imagePullPolicy
			try {
				image: input.providers.deutscheboerse.image?
			}
			if input.providers.deutscheboerse.salt != _|_ {
				args: ["-salt", input.providers.deutscheboerse.salt]
			}
			env: [_goMemLimit]
			ports: [{name: "http", containerPort: 8080}]
			// It serves no health endpoint, and an answer depends on Deutsche
			// Börse, so a listening socket is all there is to check.
			livenessProbe: tcpSocket: port:  "http"
			readinessProbe: tcpSocket: port: "http"
			resources: input.resources.deutscheboerseProvider
		}
	}
}
