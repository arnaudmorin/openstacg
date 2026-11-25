// Package all registers every service's commands.
package all

import (
	_ "gopenstackclient/internal/svc/common"
	_ "gopenstackclient/internal/svc/compute"
	_ "gopenstackclient/internal/svc/identity"
	_ "gopenstackclient/internal/svc/image"
	_ "gopenstackclient/internal/svc/network"
	_ "gopenstackclient/internal/svc/object"
	_ "gopenstackclient/internal/svc/volume"
)
