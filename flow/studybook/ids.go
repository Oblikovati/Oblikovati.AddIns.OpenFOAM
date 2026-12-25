// SPDX-License-Identifier: GPL-3.0-or-later

package studybook

import "crypto/rand"

// idRandom is the number of random characters of a study ID, 60 bits. The case
// store has only this ID (ADR-0013), so it must be different between documents.
const idRandom = 12

// newStudyID has only the characters that a case folder permits.
func newStudyID() string { return "S" + rand.Text()[:idRandom] }
