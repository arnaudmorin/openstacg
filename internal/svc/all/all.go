// Package all registers every service's commands.
package all

import (
	_ "github.com/arnaudmorin/openstacg/internal/svc/common"
	_ "github.com/arnaudmorin/openstacg/internal/svc/compute"
	_ "github.com/arnaudmorin/openstacg/internal/svc/identity"
	_ "github.com/arnaudmorin/openstacg/internal/svc/image"
	_ "github.com/arnaudmorin/openstacg/internal/svc/network"
	_ "github.com/arnaudmorin/openstacg/internal/svc/volume"
	_ "github.com/arnaudmorin/openstacg/internal/svc/workflow"
)
