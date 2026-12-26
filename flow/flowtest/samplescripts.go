// SPDX-License-Identifier: GPL-3.0-or-later

package flowtest

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"oblikovati.org/flow/flow/casegen"
)

// The samples that the postProcess of PipeRunner writes, and their values.
const (
	PipePlane          = "mid"
	PipeStreamlines    = "jet"
	PipeWalls          = "walls"
	PipePlaneArea      = 5e-5         // m²
	PipePlaneSpeed     = 0.002        // m/s
	PipeLineLength     = 0.1          // m, the longest of the two lines
	PipeWallShear      = 1.6e-6       // m²/s², kinematic wall shear stress of the pipe
	PipeForceX         = 5.293129e-6  // N, total axial force on the pipe bore
	PipeForcePressureX = -2.969198e-9 // N, pressure part of the axial force on the pipe bore
	PipeForceViscousX  = 5.2960985e-6 // N, viscous part of the axial force on the pipe bore
)

// SampleScript is a postProcess that writes a result for each of the names, as
// OpenFOAM does for a request file in system/. It also writes force.dat and moment.dat
// for any system/flowForce_* request and time 0 mesh VTP files for any system/flowMesh_* request.
// The time is that of PipeRunner.
//
//	runner.Scripts["postProcess"] = flowtest.SampleScript([]string{"mid"}, nil, nil)
func SampleScript(planes, streamlines, patches []string) Script {
	return Script{Log: completeLog, BeforeEnd: func(caseFolder string) {
		samples, sampleErr := filepath.Glob(filepath.Join(caseFolder, "system", "flowSample_*"))
		forces, forceErr := filepath.Glob(filepath.Join(caseFolder, "system", "flowForce_*"))
		meshes, meshErr := filepath.Glob(filepath.Join(caseFolder, "system", "flowMesh_*"))
		if sampleErr != nil || forceErr != nil || meshErr != nil || len(samples)+len(forces)+len(meshes) == 0 {
			panic(fmt.Sprintf("got the request files %q/%q/%q and errors %v/%v/%v, expected one or more", samples, forces, meshes, sampleErr, forceErr, meshErr))
		}
		for _, path := range samples {
			writeSamples(caseFolder, casegen.File{Path: "system/" + filepath.Base(path)}, planes, streamlines, patches)
		}
		for _, path := range forces {
			writeForces(caseFolder, path)
		}
		for _, path := range meshes {
			writeMeshSamples(caseFolder, path)
		}
	}}
}

func writeMeshSamples(caseFolder, dictPath string) {
	raw, err := os.ReadFile(dictPath)
	if err != nil {
		panic(fmt.Sprintf("read mesh request %q: %v", dictPath, err))
	}
	req := casegen.File{Path: "system/" + filepath.Base(dictPath)}
	files := map[string]string{}
	text := string(raw)
	if strings.Contains(text, "type patch;") {
		files[casegen.MeshSurfaceFile(req, casegen.MeshWalls)] = WallFile()
	} else {
		name := meshPlaneSurfaceName(text)
		files[casegen.MeshSurfaceFile(req, name)] = PlaneFile()
	}
	if err := writeFiles(caseFolder, files); err != nil {
		panic(fmt.Sprintf("the mesh samples cannot be written: %v, expected a case folder", err))
	}
}

func meshPlaneSurfaceName(text string) string {
	_, after, ok := strings.Cut(text, "surfaces\n")
	if !ok {
		return "section"
	}
	for line := range strings.Lines(after) {
		if trimmed := strings.TrimSpace(line); trimmed != "" && trimmed != "{" {
			return trimmed
		}
	}
	return "section"
}

func writeForces(caseFolder, dictPath string) {
	const time = "87"
	raw, err := os.ReadFile(dictPath)
	if err != nil {
		panic(fmt.Sprintf("read force request %q: %v", dictPath, err))
	}
	base := filepath.Base(dictPath)
	files := map[string]string{}
	force := ForceDatFile([3]float64{PipeForceX, 0, 0}, [3]float64{PipeForcePressureX, 0, 0}, [3]float64{PipeForceViscousX, 0, 0})
	moment := ForceDatFile([3]float64{}, [3]float64{}, [3]float64{})
	for line := range strings.Lines(string(raw)) {
		if fn := strings.TrimSpace(line); strings.HasPrefix(fn, base+"_") {
			files["postProcessing/"+fn+"/"+time+"/force.dat"] = force
			files["postProcessing/"+fn+"/"+time+"/moment.dat"] = moment
		}
	}
	if err := writeFiles(caseFolder, files); err != nil {
		panic(fmt.Sprintf("the forces cannot be written: %v, expected a case folder", err))
	}
}

// ForceDatFile formats a force.dat or moment.dat file in the format of OpenFOAM v2606/v2612
// at time 87 with CofR (0 0 0).
//
//	text := flowtest.ForceDatFile([3]float64{2, 0, 0}, [3]float64{0, 0, 0}, [3]float64{2, 0, 0})
func ForceDatFile(total, pressure, viscous [3]float64) string {
	return fmt.Sprintf("# Force\n# CofR            : (0 0 0)\n#\n"+
		"# Time            \ttotal_x total_y total_z\tpressure_x pressure_y pressure_z\tviscous_x viscous_y viscous_z\n"+
		"87                %.10e %.10e %.10e %.10e %.10e %.10e %.10e %.10e %.10e\n",
		total[0], total[1], total[2],
		pressure[0], pressure[1], pressure[2],
		viscous[0], viscous[1], viscous[2],
	)
}

func writeSamples(caseFolder string, request casegen.File, planes, streamlines, patches []string) {
	const time = "87"
	files := map[string]string{}
	for _, name := range planes {
		files[casegen.SectionFile(request, time, name)] = PlaneFile()
	}
	for _, name := range streamlines {
		files[casegen.StreamlineFile(request, time, name)] = TracksFile(PipeLineLength)
	}
	for _, name := range patches {
		files[casegen.SampledPatchPath(request, time, name)] = WallFile()
	}
	if err := writeFiles(caseFolder, files); err != nil {
		panic(fmt.Sprintf("the samples cannot be written: %v, expected a case folder", err))
	}
}

// PlaneFile is a VTP file with one triangle of PipePlaneArea. Its pressure is half
// of PipeInletPressure, and its largest speed is PipePlaneSpeed.
//
//	text := flowtest.PlaneFile()
func PlaneFile() string {
	half := PipeInletPressure / 2
	return polyDataFile("NumberOfPoints='3' NumberOfPolys='1'",
		"<Points>"+dataArray("Points", 3, "0.05 0 0 0.05 0.01 0 0.05 0 0.01")+"</Points>"+
			"<Polys>"+dataArray("connectivity", 1, "0 1 2")+dataArray("offsets", 1, "3")+"</Polys>"+
			"<PointData>"+dataArray("p", 1, fmt.Sprint(half, half, half))+
			dataArray("U", 3, fmt.Sprintf("%g 0 0 0 0 0 0 0 0", PipePlaneSpeed))+"</PointData>")
}

// The shape of WallFile.
const (
	wallRings, wallSides = 11, 8
	wallRadius           = 0.005 // m
)

// WallFile is a VTP file with the bore of the pipe, which goes along x from 0 to
// PipeLineLength. Its pressure falls from PipeInletPressure to 0 with x.
//
//	text := flowtest.WallFile()
func WallFile() string {
	var places, pressures, corners, ends strings.Builder
	for i := range wallRings * wallSides {
		part, angle := float64(i/wallSides)/(wallRings-1), 2*math.Pi*float64(i%wallSides)/wallSides
		fmt.Fprintf(&places, "%g %g %g ", part*PipeLineLength, wallRadius*math.Cos(angle), wallRadius*math.Sin(angle))
		fmt.Fprintf(&pressures, "%g ", (1-part)*PipeInletPressure)
	}
	squares := (wallRings - 1) * wallSides
	for i := range squares {
		next := i - i%wallSides + (i+1)%wallSides
		fmt.Fprintf(&corners, "%d %d %d %d ", i, next, next+wallSides, i+wallSides)
		fmt.Fprintf(&ends, "%d ", 4*(i+1))
	}
	points := wallRings * wallSides
	return polyDataFile(fmt.Sprintf("NumberOfPoints='%d' NumberOfPolys='%d'", points, squares),
		"<Points>"+dataArray("Points", 3, places.String())+"</Points>"+
			"<Polys>"+dataArray("connectivity", 1, corners.String())+dataArray("offsets", 1, ends.String())+"</Polys>"+
			"<PointData>"+dataArray(casegen.FieldPressure, 1, pressures.String())+
			dataArray(casegen.FieldVelocity, 3, strings.Repeat("0 0 0 ", points))+
			dataArray(casegen.FieldShear, 3, strings.Repeat(fmt.Sprintf("%g 0 0 ", -PipeWallShear), points))+"</PointData>")
}

// TracksFile is a VTP file with a line along x of a length in metres, and a line
// that has only the seed.
//
//	text := flowtest.TracksFile(0.1)
func TracksFile(lengthM float64) string {
	return polyDataFile("NumberOfPoints='3' NumberOfLines='2'",
		"<Points>"+dataArray("Points", 3, fmt.Sprintf("0 0 0 %g 0 0 0 0 0", lengthM))+"</Points>"+
			"<Lines>"+dataArray("connectivity", 1, "0 1 2")+dataArray("offsets", 1, "2 3")+"</Lines>"+
			"<PointData>"+dataArray("p", 1, "1 0 1")+dataArray("U", 3, strings.Repeat("0.002 0 0 ", 3))+"</PointData>")
}

// LongTrackFile is a VTP file with a line of 0.1 m that has a number of points, at
// least 2, and a line that has only the seed.
//
//	text := flowtest.LongTrackFile(6780)
func LongTrackFile(points int) string {
	var places, indices strings.Builder
	for i := range points {
		fmt.Fprintf(&places, "%g 0 0 ", 0.1*float64(i)/float64(points-1))
		fmt.Fprintf(&indices, "%d ", i)
	}
	return polyDataFile(fmt.Sprintf("NumberOfPoints='%d' NumberOfLines='2'", points),
		"<Points>"+dataArray("Points", 3, places.String())+"</Points>"+
			"<Lines>"+dataArray("connectivity", 1, indices.String()+"0")+dataArray("offsets", 1, fmt.Sprint(points, points+1))+"</Lines>"+
			"<PointData>"+dataArray("p", 1, strings.Repeat("0 ", points))+dataArray("U", 3, strings.Repeat("0.002 0 0 ", points))+"</PointData>")
}

func polyDataFile(counts, body string) string {
	return "<VTKFile type='PolyData'><PolyData><Piece " + counts + ">" + body + "</Piece></PolyData></VTKFile>\n"
}

func dataArray(name string, components int, values string) string {
	return fmt.Sprintf("<DataArray type='Float32' Name='%s' NumberOfComponents='%d' format='ascii'>%s</DataArray>", name, components, values)
}
