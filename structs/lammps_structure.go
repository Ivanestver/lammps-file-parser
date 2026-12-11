package structs

import (
	"bufio"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type DimentionType = int

// type AtomType = Pair[int, float64]           // atomID, atomMass
//type BondType = Tuple[int, float64, float64] // bondID, sth1, sth2

type AtomType struct {
	AtomType  int
	AtomMass  float64
	AtomLabel string
}

type BondType struct {
	BondID   int
	Strength float64
	Length   float64
}

const (
	DimentionTypeX DimentionType = iota
	DimentionTypeY
	DimentionTypeZ
	DimentionCount
)

const (
	DimentionLowerValue int = iota
	DimentionUpperValue
	DimentionBorderCount
)

type Space [DimentionCount][DimentionBorderCount]float64

func (space *Space) GetAxisLength(dimType DimentionType) float64 {
	return (*space)[dimType][DimentionUpperValue] - (*space)[dimType][DimentionLowerValue]
}

type LammpsStruct struct {
	FileName       string
	Atoms          []Atom
	PairIJCoeffs   []IPairIJ
	AtomTypes      []AtomType
	Velocities     []Velocity
	Bonds          []Bond
	BondTypes      []BondType
	SpaceDimention Space
}

func NewLammpsStruct(atomsCount, pairIJCoeffsCount, velocitiesCount, bondsCount, atomsTypesCount, bondsTypesCount int) *LammpsStruct {
	obj := &LammpsStruct{}
	obj.Atoms = make([]Atom, atomsCount)
	obj.PairIJCoeffs = make([]IPairIJ, pairIJCoeffsCount)
	obj.AtomTypes = make([]AtomType, atomsTypesCount)
	obj.Velocities = make([]Velocity, velocitiesCount)
	obj.Bonds = make([]Bond, bondsCount)
	obj.BondTypes = make([]BondType, bondsTypesCount)
	return obj
}

type _Atoms []*Atom

func (atoms _Atoms) setAtom(atom *Atom) {
	atomID := atom.AtomID - 1
	if atomID < 0 || atomID >= len(atoms) {
		panic(fmt.Sprintf("The atom's (%f, %f, %f) Atom ID (%d) is out of bounds (max: %d)",
			atom.X, atom.Y, atom.Z, atom.AtomID, len(atoms)))
	}
	atoms[atom.AtomID-1] = atom
}

type _MiddleAtom struct {
	Mass  float64
	Label string
}

type _MiddleBond struct {
	strength, length float64
}

type _LammpsMetadata struct {
	atomsCount     int
	atomTypesCount int
	bondsCount     int
	bondTypesCount int
	spaceDimention Space
	atomTypes      map[string]_MiddleAtom
	bondTypes      map[string]_MiddleBond
	atoms          _Atoms
	bonds          []*Bond
	pairIJCoeffs   []IPairIJ
	velocities     []Velocity
}

type LammpsLoader struct {
	_LammpsMetadata
	builtGlobula *LammpsStruct
	scanner      *bufio.Scanner
	content      string
}

func scannerText(scannerText string) string {
	line := strings.TrimSpace(scannerText)
	tmp := strings.ReplaceAll(line, "  ", " ")
	for len(line) != len(tmp) {
		line = tmp
		tmp = strings.ReplaceAll(tmp, "  ", " ")
	}
	return line
}

func (loader *LammpsLoader) Load(content string) (*LammpsStruct, error) {
	loader.content = content
	loader.scanner = bufio.NewScanner(strings.NewReader(content))
	if err := loader.load(); err != nil {
		return nil, err
	}
	loader.scanner = nil
	return loader.builtGlobula, nil
}

func (loader *LammpsLoader) load() error {
	if err := loader.loadMetadata(); err != nil {
		return err
	}
	for loader.scanner.Scan() {
		txt := scannerText(loader.scanner.Text())
		if strings.Contains(txt, "Masses") {
			if err := loader.loadMasses(); err != nil {
				return err
			}
		} else if strings.Contains(txt, "PairIJ Coeffs") {
			if err := loader.loadPairIJCoeffs(); err != nil {
				return err
			}
		} else if strings.Contains(txt, "Bond Coeffs") {
			if err := loader.loadBondTypes(); err != nil {
				return err
			}
		} else if strings.Contains(txt, "Atoms") {
			if err := loader.loadAtoms(); err != nil {
				return err
			}
		} else if strings.Contains(txt, "Velocities") {
			if err := loader.loadVelocities(); err != nil {
				return err
			}
		} else if strings.Contains(txt, "Bonds") {
			if err := loader.loadBonds(); err != nil {
				return err
			}
		} else {
			continue
		}
	}
	if err := loader.constructLammpsStruct(); err != nil {
		return err
	}
	return nil
}

func (loader *LammpsLoader) loadMetadata() error {
	// read atoms section
	if err := readMetadata(loader, &loader.atomsCount, "atoms"); err != nil {
		return err
	}
	loader.atoms = make([]*Atom, loader.atomsCount)

	// read atoms types section
	if err := readMetadata(loader, &loader.atomTypesCount, "atom types"); err != nil {
		return err
	}
	loader.atomTypes = make(map[string]_MiddleAtom)

	// read bonds section
	if err := readMetadata(loader, &loader.bondsCount, "bonds"); err != nil {
		return err
	}
	loader.bondTypes = make(map[string]_MiddleBond)

	// read bonds types section
	if err := readMetadata(loader, &loader.bondTypesCount, "bond types"); err != nil {
		return err
	}

	// read space dimention section
	if err := readSpaceDimentionSection(loader); err != nil {
		return err
	}

	return nil
}

func getNumber(s string) (int, error) {
	if len(s) == 0 {
		return 0, errors.New("string is empty")
	}

	isNumber := func(b byte) bool { return '0' <= b && b <= '9' }

	var builder strings.Builder
	currentSymbol := 0
	for isNumber(s[currentSymbol]) && currentSymbol < len(s) {
		builder.WriteByte(s[currentSymbol])
		currentSymbol++
	}
	return strconv.Atoi(builder.String())
}

func readMetadata(loader *LammpsLoader, metadata *int, sectionName string) error {
	scanner := bufio.NewScanner(strings.NewReader(loader.content))
	for scanner.Scan() && !strings.Contains(scannerText(scanner.Text()), sectionName) {
	}

	line := scannerText(scanner.Text())
	if len(line) == 0 {
		return errors.New("Could not find " + sectionName + " section")
	}
	if line[0] < '0' || line[0] > '9' {
		return errors.New("Could not find " + sectionName + " section")
	}
	if count, err := getNumber(line); err == nil {
		*metadata = count
	}
	return nil
}

func readSpaceDimentionSection(loader *LammpsLoader) error {
	scanner := bufio.NewScanner(strings.NewReader(loader.content))
	for scanner.Scan() {
		line := scannerText(scanner.Text())
		if strings.Contains(line, "xlo") {
			readSpaceDimention(loader, line, DimentionTypeX)
		} else if strings.Contains(line, "ylo") {
			readSpaceDimention(loader, line, DimentionTypeY)
		} else if strings.Contains(line, "zlo") {
			readSpaceDimention(loader, line, DimentionTypeZ)
		} else {
			continue
		}
	}
	return nil
}

func readSpaceDimention(loader *LammpsLoader, line string, dimentionType DimentionType) error {
	// Suppose that line is already purified
	part := strings.Split(line, " ")
	// The template is the following (in case of the X axis):
	// lower_value higher_value 'xlo' 'xhi'
	if len(part) != 4 {
		return fmt.Errorf("wrong structure in the space dimention section: %d", dimentionType)
	}
	lowerValue, err := strconv.ParseFloat(part[0], 64)
	if err != nil {
		return err
	}
	upperValue, err := strconv.ParseFloat(part[1], 64)
	if err != nil {
		return err
	}
	loader.spaceDimention[int(dimentionType)][DimentionLowerValue] = lowerValue
	loader.spaceDimention[int(dimentionType)][DimentionUpperValue] = upperValue
	return nil
}

func (loader *LammpsLoader) loadMasses() error {
	loader.scanner.Scan()

	for atomTypeLineNumber := 0; atomTypeLineNumber < loader.atomTypesCount && loader.scanner.Scan(); atomTypeLineNumber++ {
		line := scannerText(loader.scanner.Text())
		if len(line) == 0 {
			break
		}
		parts := strings.Split(line, " ")
		if len(parts) < 2 || len(parts) > 4 {
			return fmt.Errorf("wrong line in the Masses section (line number in there: %d)", atomTypeLineNumber+1)
		}
		number := parts[0]
		mass, err := strconv.ParseFloat(parts[1], 64)
		if err != nil {
			return err
		}
		var label string
		if len(parts) == 4 {
			label = parts[3]
		} else {
			return errors.New("отсутсвуют названия элементов в Masses")
		}
		loader.atomTypes[number] = _MiddleAtom{
			Mass:  mass,
			Label: label,
		}
	}

	return nil
}

func (loader *LammpsLoader) loadPairIJCoeffs() error {
	header := loader.scanner.Text()
	headerParts := strings.Split(header, "#")
	if len(headerParts) < 2 {
		return errors.New("задайте тип PairIJ")
	}
	pairIJFactory := NewPairIJFactory(headerParts[1])
	loader.scanner.Scan()
	for loader.scanner.Scan() {
		line := loader.scanner.Text()
		if len(line) == 0 { // The section has ended
			return nil
		}
		if pairIJ, err := pairIJFactory.CreateFromLine(line); err == nil {
			loader.pairIJCoeffs = append(loader.pairIJCoeffs, pairIJ)
		} else {
			return err
		}
	}
	return nil
}

func (loader *LammpsLoader) loadBondTypes() error {
	loader.scanner.Scan()

	for bondTypeLineNumber := 0; bondTypeLineNumber < loader.bondTypesCount && loader.scanner.Scan(); bondTypeLineNumber++ {
		parts := strings.Split(scannerText(loader.scanner.Text()), " ")
		if len(parts) < 3 {
			return fmt.Errorf("wrong line in the Bond Coeffs section (line number in there: %d)", bondTypeLineNumber+1)
		}
		number := parts[0]
		strength, err := strconv.ParseFloat(parts[1], 64)
		if err != nil {
			return err
		}
		length, err := strconv.ParseFloat(parts[2], 64)
		if err != nil {
			return err
		}
		loader.bondTypes[number] = _MiddleBond{
			strength: strength,
			length:   length,
		}
	}

	return nil
}

func (loader *LammpsLoader) loadAtoms() error {
	loader.scanner.Scan()

	for atomLineNumber := 0; atomLineNumber < loader.atomsCount && loader.scanner.Scan(); atomLineNumber++ {
		parts := strings.Split(scannerText(loader.scanner.Text()), " ")
		if len(parts) < 7 {
			return fmt.Errorf("wrong line in the Atoms section (line number in there: %d)", atomLineNumber+1)
		}

		atomID, err := strconv.ParseInt(parts[0], 10, 64)
		if err != nil {
			return err
		}

		polymerID, err := strconv.Atoi(parts[1])
		if err != nil {
			return err
		}

		atomTypeNumber := parts[2]
		atomType, _ := strconv.Atoi(atomTypeNumber)

		Q, err := strconv.ParseFloat(clearNumber(parts[3]), 64)
		if err != nil {
			return err
		}

		x, err := strconv.ParseFloat(clearNumber(parts[4]), 64)
		if err != nil {
			return err
		}

		y, err := strconv.ParseFloat(clearNumber(parts[5]), 64)
		if err != nil {
			return err
		}

		z, err := strconv.ParseFloat(clearNumber(parts[6]), 64)
		if err != nil {
			return err
		}

		nx, err := strconv.Atoi(parts[7])
		if err != nil {
			return err
		}

		ny, err := strconv.Atoi(parts[8])
		if err != nil {
			return err
		}

		nz, err := strconv.Atoi(parts[9])
		if err != nil {
			return err
		}

		atom := NewAtom(loader.atomTypes[atomTypeNumber].Label,
			int(atomID),
			polymerID,
			atomType,
			Q,
			x,
			y,
			z,
			nx,
			ny,
			nz)

		loader.atoms.setAtom(atom)
	}
	return nil
}

func (loader *LammpsLoader) loadVelocities() error {
	loader.scanner.Scan()
	for loader.scanner.Scan() {
		line := loader.scanner.Text()
		if len(line) == 0 {
			return nil
		}
		parts := strings.Split(line, " ")
		if len(parts) != 4 {
			return fmt.Errorf("в строке \"%s\" секции \"Velocities\" должно быть 4 параметра", line)
		}

		atomID, err := strconv.Atoi(parts[0])
		if err != nil {
			return err
		}

		vx, err := strconv.ParseFloat(parts[1], 64)
		if err != nil {
			return err
		}

		vy, err := strconv.ParseFloat(parts[2], 64)
		if err != nil {
			return err
		}

		vz, err := strconv.ParseFloat(parts[3], 64)
		if err != nil {
			return err
		}

		loader.velocities = append(loader.velocities, Velocity{
			AtomID: atomID,
			VX:     vx,
			VY:     vy,
			VZ:     vz,
		})
	}
	return nil
}

func (loader *LammpsLoader) loadBonds() error {
	loader.scanner.Scan()

	loader.bonds = make([]*Bond, 0)
	for bondLineNumber := 0; bondLineNumber < loader.bondsCount && loader.scanner.Scan(); bondLineNumber++ {
		parts := strings.Split(scannerText(loader.scanner.Text()), " ")
		if len(parts) < 4 {
			return fmt.Errorf("wrong line in the Bonds section (line number in there: %d)", bondLineNumber+1)
		}
		bondID, err := strconv.Atoi(parts[0])
		if err != nil {
			return err
		}

		connectionType, err := strconv.Atoi(parts[1])
		if err != nil {
			return err
		}

		firstAtomID, err := strconv.ParseInt(parts[2], 10, 64)
		if err != nil {
			return err
		}

		secondAtomID, err := strconv.ParseInt(parts[3], 10, 64)
		if err != nil {
			return err
		}

		bond := NewBond(bondID, connectionType, [2]int{int(firstAtomID), int(secondAtomID)})
		loader.bonds = append(loader.bonds, bond)
	}
	return nil
}

func (loader *LammpsLoader) constructLammpsStruct() error {
	loader.builtGlobula = NewLammpsStruct(len(loader.atoms), len(loader.pairIJCoeffs), len(loader.velocities), len(loader.bonds), len(loader.atomTypes), len(loader.bondTypes))
	for i := range loader.atoms {
		loader.builtGlobula.Atoms[i] = *loader.atoms[i]
	}

	loader.builtGlobula.PairIJCoeffs = loader.pairIJCoeffs
	slices.SortFunc(loader.builtGlobula.PairIJCoeffs, func(left, right IPairIJ) int {
		return left.Compare(right)
	})

	j := 0
	for atomTypeS := range loader.atomTypes {
		if atomType, err := strconv.Atoi(atomTypeS); err == nil {
			loader.builtGlobula.AtomTypes[j] = AtomType{
				AtomType:  atomType,
				AtomMass:  loader.atomTypes[atomTypeS].Mass,
				AtomLabel: loader.atomTypes[atomTypeS].Label,
			}
		}
		j++
	}

	slices.SortFunc(loader.builtGlobula.AtomTypes, func(t1, t2 AtomType) int {
		if t1.AtomType < t2.AtomType {
			return -1
		} else if t1.AtomType == t2.AtomType {
			return 0
		} else {
			return 1
		}
	})

	loader.builtGlobula.Velocities = loader.velocities
	slices.SortFunc(loader.builtGlobula.Velocities, func(left, right Velocity) int {
		if left.AtomID < right.AtomID {
			return -1
		} else if left.AtomID > right.AtomID {
			return 1
		} else {
			return 0
		}
	})

	for i := range loader.bonds {
		loader.builtGlobula.Bonds[i] = *loader.bonds[i]
	}
	j = 0
	for bondTypeS := range loader.bondTypes {
		if bondType, err := strconv.Atoi(bondTypeS); err == nil {
			loader.builtGlobula.BondTypes[j] = BondType{
				BondID:   bondType,
				Strength: loader.bondTypes[bondTypeS].strength,
				Length:   loader.bondTypes[bondTypeS].length,
			}
		} else {
			return err
		}
		j++
	}
	slices.SortFunc(loader.builtGlobula.BondTypes, func(t1, t2 BondType) int {
		if t1.BondID < t2.BondID {
			return -1
		} else if t1.BondID == t2.BondID {
			return 0
		} else {
			return 1
		}
	})

	for i := 0; i < len(loader.builtGlobula.SpaceDimention); i++ {
		for k := 0; k < len(loader.builtGlobula.SpaceDimention[i]); k++ {
			loader.builtGlobula.SpaceDimention[i][k] = loader.spaceDimention[i][k]
		}
	}

	return nil
}

func clearNumber(num string) string {
	pattern := `[-]?\d{1,2}(\.\d*)*(e(\+|\-)\d{1,2})*`
	expr, err := regexp.Compile(pattern)
	if err != nil {
		return ""
	}
	return expr.FindString(num)
}
