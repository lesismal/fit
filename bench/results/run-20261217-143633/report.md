### proxy, HTTP/1.1

| Server  |     TPS [↓1] | CPU EER [↓2] | MEM EER [↓3] |     p99 |  CPU | Peak memory | KiB/in-flight | Backend CPU | Errors |
| ------- | -----------: | -----------: | -----------: | ------: | ---: | ----------: | ------------: | ----------: | -----: |
| traefik | 161,267 100% |  23,368 100% |   1,501 100% | 4.88 ms | 6.90 |     107 MiB |         358.0 |        1.48 |      0 |

### proxy, h2c

| Server  |     TPS [↓1] | CPU EER [↓2] | MEM EER [↓3] |     Mean / max |  CPU | Peak memory | KiB/in-flight | Backend CPU | Errors |
| ------- | -----------: | -----------: | -----------: | -------------: | ---: | ----------: | ------------: | ----------: | -----: |
| traefik | 106,594 100% |  15,318 100% |     176 100% | 19.19 / 104 ms | 6.96 |     607 MiB |         294.8 |        1.08 |      0 |

### proxy, h2

| Server  |     TPS [↓1] | CPU EER [↓2] | MEM EER [↓3] |     Mean / max |  CPU | Peak memory | KiB/in-flight | Backend CPU | Errors |
| ------- | -----------: | -----------: | -----------: | -------------: | ---: | ----------: | ------------: | ----------: | -----: |
| traefik | 104,503 100% |  14,995 100% |     178 100% | 19.56 / 104 ms | 6.97 |     588 MiB |         285.6 |        1.08 |      0 |

### proxy, HTTP/3

| Server  |     TPS [↓1] | CPU EER [↓2] | MEM EER [↓3] |    Mean / max |  CPU | Peak memory | KiB/in-flight | Backend CPU | Errors |
| ------- | -----------: | -----------: | -----------: | ------------: | ---: | ----------: | ------------: | ----------: | -----: |
| traefik | 132,304 100% |  19,081 100% |     219 100% | 15.49 / 75 ms | 6.93 |     605 MiB |         293.6 |        1.30 |      0 |

### Idle connections, bytes each

| Server  |  http1 [↑1] |    tls [↑2] |      ws [↑3] |
| ------- | ----------: | ----------: | -----------: |
| traefik | 22,020 100% | 44,521 100% | 120,147 100% |

With 10,000 connections of each kind; lower is better.

