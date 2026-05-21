package tspp

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/atotto/clipboard"
)

var errTSPNotFound = errors.New("tspp requires task-spooler (tsp), which was not found")

var stateIcons = map[string]string{
	"running":  "> running",
	"queued":   ". queued",
	"finished": "+ finished",
	"skipped":  "- skipped",
	"failed":   "! failed",
}

var dateTokenRe = regexp.MustCompile(`^[\d./]+$`)
var multiSpaceRe = regexp.MustCompile(`\s{2,}`)
var taskLineRe = regexp.MustCompile(`^\s*(\d+)\s+(running|queued|finished|skipped|failed)\s+(.*)$`)

var nativeEndian binary.ByteOrder

const (
	protocolVersion       = 730
	maxOutputPreviewBytes = 512 * 1024

	colIDWidth     = 5
	colStateWidth  = 14
	colOutputWidth = 22
	colErrWidth    = 8
	colTimeWidth   = 20
	colGap         = "  "
	colMaxCmdWidth = 80
)

const (
	msgKillServer int32 = iota
	msgNewJob
	msgNewJobOK
	msgRunJob
	msgRunJobOK
	msgEndJob
	msgList
	msgListLine
	msgClearFinished
	msgAskOutput
	msgAnswerOutput
	msgRemoveJob
	msgRemoveJobOK
	msgWaitJob
	msgWaitRunningJob
	msgWaitJobOK
	msgUrgent
	msgUrgentOK
	msgGetState
	msgAnswerState
	msgSwapJobs
	msgSwapJobsOK
	msgInfo
	msgInfoData
	msgSetMaxSlots
	msgGetMaxSlots
	msgGetMaxSlotsOK
	msgGetVersion
	msgVersion
	msgNewJobNOK
)

type Row struct {
	ID        string
	State     string
	Output    string
	Error     string
	Time      string
	Command   string
	CommandUI string
	Display   string
	Removable bool
}

type Manager struct {
	tspPath string
}

type socketClient struct {
	tspPath string
}

type protocolMsg struct {
	Type int32
	Data [9]int32
}

type outputMeta struct {
	Path        string
	PID         int
	StoreOutput bool
}

func NewManager() (*Manager, error) {
	tspPath, err := exec.LookPath("tsp")
	if err != nil {
		return nil, fmt.Errorf("%w\n\nPlease install tsp before running tspp.\n\n  - Source & docs: https://viric.name/soft/ts/\n  - Debian/Ubuntu: sudo apt install task-spooler", errTSPNotFound)
	}
	return &Manager{tspPath: tspPath}, nil
}

func ForwardToTSP(args []string) error {
	tspPath, err := exec.LookPath("tsp")
	if err != nil {
		return fmt.Errorf("%w\n\nPlease install tsp before running tspp.\n\n  - Source & docs: https://viric.name/soft/ts/\n  - Debian/Ubuntu: sudo apt install task-spooler", errTSPNotFound)
	}
	cmd := exec.Command(tspPath, args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func (m *Manager) Refresh() (string, []Row, error) {
	output, err := m.socket().listOutput()
	if err != nil {
		return "", nil, err
	}
	header, rows := parseTSPOutput(output)
	return header, rows, nil
}

func (m *Manager) Remove(id string) error {
	_ = m.KillJob(id)
	jobID, err := strconv.Atoi(id)
	if err != nil {
		return err
	}
	return m.socket().requestAck(msgRemoveJob, int32(jobID), msgRemoveJobOK)
}

func (m *Manager) KillJob(id string) error {
	jobID, err := strconv.Atoi(id)
	if err != nil {
		return err
	}
	meta, err := m.socket().getOutputMeta(int32(jobID))
	if err != nil {
		return err
	}
	if meta.PID <= 0 {
		return fmt.Errorf("task %s is not running", id)
	}
	err = syscall.Kill(-meta.PID, syscall.SIGTERM)
	if err != nil {
		return err
	}
	return err
}

func (m *Manager) BringToFront(id string) error {
	jobID, err := strconv.Atoi(id)
	if err != nil {
		return err
	}
	return m.socket().requestAck(msgUrgent, int32(jobID), msgUrgentOK)
}

func (m *Manager) ClearFinished() error {
	return m.socket().sendOnly(msgClearFinished, 0)
}

func (m *Manager) KillServer() error {
	return m.socket().sendOnly(msgKillServer, 0)
}

func (m *Manager) JobOutput(id string) (string, error) {
	jobID, err := strconv.Atoi(id)
	if err != nil {
		return "", err
	}
	meta, err := m.socket().getOutputMeta(int32(jobID))
	if err != nil {
		return "", err
	}
	if !meta.StoreOutput {
		return "", errors.New("the output is not stored")
	}
	if meta.Path == "" {
		return "", errors.New("the output file is not created yet")
	}
	return readOutputPreview(meta.Path, maxOutputPreviewBytes)
}

func (m *Manager) JobInfo(id string) (string, error) {
	jobID, err := strconv.Atoi(id)
	if err != nil {
		return "", err
	}
	return m.socket().jobInfo(int32(jobID))
}

func (m *Manager) JobCommand(id string) (string, error) {
	info, err := m.JobInfo(id)
	if err != nil {
		return "", err
	}
	command := extractCommandFromInfo(info)
	if command == "" {
		return "", errors.New("command not found in job info")
	}
	return command, nil
}

func (m *Manager) JobPID(id string) (string, error) {
	jobID, err := strconv.Atoi(id)
	if err != nil {
		return "", err
	}
	meta, err := m.socket().getOutputMeta(int32(jobID))
	if err != nil {
		return "", err
	}
	return strconv.Itoa(meta.PID), nil
}

func (m *Manager) JobOutputFile(id string) (string, error) {
	jobID, err := strconv.Atoi(id)
	if err != nil {
		return "", err
	}
	meta, err := m.socket().getOutputMeta(int32(jobID))
	if err != nil {
		return "", err
	}
	if !meta.StoreOutput {
		return "", errors.New("the output is not stored")
	}
	if meta.Path == "" {
		return "", errors.New("the output file is not created yet")
	}
	return meta.Path, nil
}

func (m *Manager) Copy(text string) error {
	if strings.TrimSpace(text) == "" {
		return errors.New("nothing to copy")
	}
	return clipboard.WriteAll(text)
}

func (m *Manager) socket() *socketClient {
	return &socketClient{tspPath: m.tspPath}
}

func (c *socketClient) listOutput() (string, error) {
	conn, err := c.connect()
	if err != nil {
		return "", err
	}
	defer conn.Close()

	if err := c.checkVersion(conn); err != nil {
		return "", err
	}
	if err := writeProtocolMsg(conn, protocolMsg{Type: msgList}); err != nil {
		return "", err
	}

	var output bytes.Buffer
	for {
		msg, err := readProtocolMsg(conn)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", err
		}
		if msg.Type != msgListLine {
			return "", fmt.Errorf("unexpected protocol message: %d", msg.Type)
		}
		line, err := readCString(conn, int(msg.Data[0]))
		if err != nil {
			return "", err
		}
		output.WriteString(line)
	}
	return output.String(), nil
}

func (c *socketClient) jobInfo(jobID int32) (string, error) {
	conn, err := c.connect()
	if err != nil {
		return "", err
	}
	defer conn.Close()

	if err := c.checkVersion(conn); err != nil {
		return "", err
	}
	if err := writeProtocolMsg(conn, protocolMsg{Type: msgInfo, Data: [9]int32{jobID}}); err != nil {
		return "", err
	}

	msg, err := readProtocolMsg(conn)
	if err != nil {
		return "", err
	}
	switch msg.Type {
	case msgInfoData:
		data, err := io.ReadAll(conn)
		if err != nil {
			return "", err
		}
		return strings.TrimRight(string(data), "\n"), nil
	case msgListLine:
		line, err := readCString(conn, int(msg.Data[0]))
		if err != nil {
			return "", err
		}
		return "", errors.New(strings.TrimSpace(line))
	default:
		return "", fmt.Errorf("unexpected protocol message: %d", msg.Type)
	}
}

func (c *socketClient) getOutputMeta(jobID int32) (outputMeta, error) {
	conn, err := c.connect()
	if err != nil {
		return outputMeta{}, err
	}
	defer conn.Close()

	if err := c.checkVersion(conn); err != nil {
		return outputMeta{}, err
	}
	if err := writeProtocolMsg(conn, protocolMsg{Type: msgAskOutput, Data: [9]int32{jobID}}); err != nil {
		return outputMeta{}, err
	}

	msg, err := readProtocolMsg(conn)
	if err != nil {
		return outputMeta{}, err
	}
	switch msg.Type {
	case msgAnswerOutput:
		meta := outputMeta{
			StoreOutput: msg.Data[1] != 0,
			PID:         int(msg.Data[2]),
		}
		if msg.Data[0] > 0 {
			path, err := readCString(conn, int(msg.Data[0]))
			if err != nil {
				return outputMeta{}, err
			}
			meta.Path = path
		}
		return meta, nil
	case msgListLine:
		line, err := readCString(conn, int(msg.Data[0]))
		if err != nil {
			return outputMeta{}, err
		}
		return outputMeta{}, errors.New(strings.TrimSpace(line))
	default:
		return outputMeta{}, fmt.Errorf("unexpected protocol message: %d", msg.Type)
	}
}

func (c *socketClient) requestAck(requestType, jobID, expectedType int32) error {
	conn, err := c.connect()
	if err != nil {
		return err
	}
	defer conn.Close()

	if err := c.checkVersion(conn); err != nil {
		return err
	}
	if err := writeProtocolMsg(conn, protocolMsg{Type: requestType, Data: [9]int32{jobID}}); err != nil {
		return err
	}
	msg, err := readProtocolMsg(conn)
	if err != nil {
		return err
	}
	switch msg.Type {
	case expectedType:
		return nil
	case msgListLine:
		line, err := readCString(conn, int(msg.Data[0]))
		if err != nil {
			return err
		}
		return errors.New(strings.TrimSpace(line))
	default:
		return fmt.Errorf("unexpected protocol message: %d", msg.Type)
	}
}

func (c *socketClient) sendOnly(requestType, jobID int32) error {
	conn, err := c.connect()
	if err != nil {
		return err
	}
	defer conn.Close()

	if err := c.checkVersion(conn); err != nil {
		return err
	}
	return writeProtocolMsg(conn, protocolMsg{Type: requestType, Data: [9]int32{jobID}})
}

func (c *socketClient) connect() (net.Conn, error) {
	path := resolveSocketPath()
	conn, err := c.dial(path)
	if err == nil {
		return conn, nil
	}
	if !canBootstrapSocket(err) {
		return nil, err
	}
	if bootErr := c.bootstrapServer(); bootErr != nil {
		return nil, bootErr
	}
	return c.dial(path)
}

func (c *socketClient) dial(path string) (net.Conn, error) {
	conn, err := net.DialTimeout("unix", path, 2*time.Second)
	if err != nil {
		return nil, err
	}
	if deadlineErr := conn.SetDeadline(time.Now().Add(5 * time.Second)); deadlineErr != nil {
		_ = conn.Close()
		return nil, deadlineErr
	}
	return conn, nil
}

func (c *socketClient) bootstrapServer() error {
	cmd := exec.Command(c.tspPath)
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	if err := cmd.Run(); err != nil {
		return err
	}
	return nil
}

func (c *socketClient) checkVersion(conn net.Conn) error {
	if err := writeProtocolMsg(conn, protocolMsg{Type: msgGetVersion}); err != nil {
		return err
	}
	msg, err := readProtocolMsg(conn)
	if err != nil {
		return err
	}
	if msg.Type != msgVersion {
		return fmt.Errorf("unexpected protocol message: %d", msg.Type)
	}
	if msg.Data[0] != protocolVersion {
		return fmt.Errorf("unsupported task-spooler protocol version: got %d, want %d", msg.Data[0], protocolVersion)
	}
	return nil
}

func resolveSocketPath() string {
	if path := os.Getenv("TS_SOCKET"); path != "" {
		return path
	}
	tmpDir := os.Getenv("TMPDIR")
	if tmpDir == "" {
		tmpDir = "/tmp"
	}
	return fmt.Sprintf("%s/socket-ts.%d", tmpDir, os.Getuid())
}

func canBootstrapSocket(err error) bool {
	var opErr *net.OpError
	if !errors.As(err, &opErr) {
		return false
	}
	return errors.Is(opErr.Err, syscall.ENOENT) || errors.Is(opErr.Err, syscall.ECONNREFUSED)
}

func writeProtocolMsg(w io.Writer, msg protocolMsg) error {
	return binary.Write(w, nativeEndian, msg)
}

func readProtocolMsg(r io.Reader) (protocolMsg, error) {
	var msg protocolMsg
	err := binary.Read(r, nativeEndian, &msg)
	if err != nil {
		return protocolMsg{}, err
	}
	return msg, nil
}

func readCString(r io.Reader, size int) (string, error) {
	if size <= 0 {
		return "", nil
	}
	buf := make([]byte, size)
	if _, err := io.ReadFull(r, buf); err != nil {
		return "", err
	}
	return strings.TrimRight(string(buf), "\x00"), nil
}

func extractCommandFromInfo(info string) string {
	for _, line := range strings.Split(info, "\n") {
		if strings.HasPrefix(line, "Command: ") {
			return strings.TrimPrefix(line, "Command: ")
		}
	}
	return ""
}

func readOutputPreview(path string, maxBytes int64) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()

	stat, err := file.Stat()
	if err != nil {
		return "", err
	}

	size := stat.Size()
	start := int64(0)
	prefix := ""
	if size > maxBytes {
		start = size - maxBytes
		prefix = fmt.Sprintf("[showing last %d KB of %d KB]\n\n", maxBytes/1024, size/1024)
	}
	if _, err := file.Seek(start, io.SeekStart); err != nil {
		return "", err
	}

	data, err := io.ReadAll(file)
	if err != nil {
		return "", err
	}
	return prefix + strings.TrimRight(string(data), "\n"), nil
}

func parseTSPOutput(output string) (string, []Row) {
	lines := strings.Split(strings.TrimSpace(output), "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) == "" {
		return renderHeader(), nil
	}

	merged := make([]string, 0, len(lines))
	for _, line := range lines[1:] {
		if strings.TrimSpace(line) == "" {
			continue
		}
		parts := strings.Fields(line)
		if isTaskLine(parts) {
			merged = append(merged, line)
			continue
		}
		if len(merged) > 0 {
			merged[len(merged)-1] += "\n" + line
		}
	}

	rows := make([]Row, 0, len(merged))
	for _, item := range merged {
		row, ok := parseTaskBlock(item)
		if ok {
			rows = append(rows, row)
		}
	}
	return renderHeader(), rows
}

func isTaskLine(parts []string) bool {
	if len(parts) < 3 {
		return false
	}
	if !isDigits(parts[0]) {
		return false
	}
	_, ok := stateIcons[parts[1]]
	return ok
}

func parseTaskBlock(block string) (Row, bool) {
	blockLines := strings.Split(block, "\n")
	first := blockLines[0]
	parts := strings.Fields(first)
	if len(parts) < 3 {
		return Row{}, false
	}

	match := taskLineRe.FindStringSubmatch(first)
	if len(match) != 4 {
		return Row{}, false
	}

	id := match[1]
	state := stateIcons[match[2]]
	rest := strings.TrimSpace(match[3])
	segments := multiSpaceRe.Split(rest, -1)
	segments = compactSegments(segments)
	if len(segments) == 0 {
		return Row{}, false
	}

	out := segments[0]
	errLevel := ""
	timeField := ""
	command := ""

	switch len(segments) {
	case 1:
		command = ""
	case 2:
		command = segments[1]
	case 3:
		if looksLikeErrLevel(segments[1]) {
			errLevel = segments[1]
		} else {
			timeField = segments[1]
		}
		command = segments[2]
	default:
		errLevel = segments[1]
		timeField = segments[2]
		command = strings.Join(segments[3:], "  ")
	}

	if len(blockLines) > 1 {
		if command != "" {
			command += "\n"
		}
		command += strings.Join(blockLines[1:], "\n")
	}

	commandOneLine := strings.Join(strings.Fields(strings.ReplaceAll(strings.ReplaceAll(command, "\\\n", " "), "\n", " ")), " ")
	if idx := strings.LastIndex(out, "/"); idx >= 0 {
		out = out[idx+1:]
	}

	row := Row{
		ID:        id,
		State:     state,
		Output:    truncateDisplay(out, colOutputWidth),
		Error:     truncateDisplay(errLevel, colErrWidth),
		Time:      truncateDisplay(timeField, colTimeWidth),
		Command:   command,
		CommandUI: truncateDisplay(commandOneLine, colMaxCmdWidth),
		Removable: true,
	}
	row.Display = strings.Join([]string{
		padDisplay(truncateDisplay(row.ID, colIDWidth), colIDWidth, true),
		padDisplay(truncateDisplay(row.State, colStateWidth), colStateWidth, false),
		padDisplay(row.Output, colOutputWidth, false),
		padDisplay(row.Error, colErrWidth, true),
		padDisplay(row.Time, colTimeWidth, true),
		row.CommandUI,
	}, colGap)

	return row, true
}

func compactSegments(items []string) []string {
	result := make([]string, 0, len(items))
	for _, item := range items {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" {
			continue
		}
		result = append(result, trimmed)
	}
	return result
}

func looksLikeErrLevel(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func renderHeader() string {
	return strings.Join([]string{
		padDisplay("ID", colIDWidth, true),
		padDisplay("State", colStateWidth, false),
		padDisplay("Output", colOutputWidth, false),
		padDisplay("E-Level", colErrWidth, true),
		padDisplay("Times", colTimeWidth, true),
		"Command",
	}, colGap)
}

func truncate(text string, width int) string {
	runes := []rune(text)
	if len(runes) <= width {
		return text
	}
	if width <= 3 {
		return string(runes[:width])
	}
	return string(runes[:width-3]) + "..."
}

func truncateDisplay(text string, width int) string {
	if width <= 0 {
		return ""
	}
	if displayWidth(text) <= width {
		return text
	}
	if width <= 3 {
		return prefixByDisplayWidth(text, width)
	}
	prefix := prefixByDisplayWidth(text, width-3)
	return prefix + "..."
}

func prefixByDisplayWidth(text string, width int) string {
	if width <= 0 {
		return ""
	}
	var out []rune
	used := 0
	for _, r := range text {
		w := runeWidth(r)
		if used+w > width {
			break
		}
		out = append(out, r)
		used += w
	}
	return string(out)
}

func padDisplay(text string, width int, alignRight bool) string {
	text = truncateDisplay(text, width)
	padding := width - displayWidth(text)
	if padding <= 0 {
		return text
	}
	spaces := strings.Repeat(" ", padding)
	if alignRight {
		return spaces + text
	}
	return text + spaces
}

func displayWidth(text string) int {
	total := 0
	for _, r := range text {
		total += runeWidth(r)
	}
	return total
}

func wrapByWidth(text string, maxCols int) []string {
	if maxCols <= 0 {
		if text == "" {
			return nil
		}
		return []string{text}
	}
	if text == "" {
		return []string{""}
	}
	var lines []string
	var current []rune
	width := 0
	for _, r := range text {
		rw := runeWidth(r)
		if width+rw > maxCols && len(current) > 0 {
			lines = append(lines, string(current))
			current = current[:0]
			width = 0
		}
		current = append(current, r)
		width += rw
	}
	if len(current) > 0 {
		lines = append(lines, string(current))
	}
	return lines
}

func runeWidth(r rune) int {
	switch {
	case r == 0:
		return 0
	case r < 0x1100:
		return 1
	case (r >= 0x1100 && r <= 0x115F) || (r >= 0x2E80 && r <= 0xA4CF) || (r >= 0xAC00 && r <= 0xD7A3) || (r >= 0xF900 && r <= 0xFAFF):
		return 2
	case r >= 0xFE00 && r <= 0xFE0F:
		return 0
	default:
		return 1
	}
}

func isDigits(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func init() {
	var test uint16 = 0x1
	if *(*byte)(unsafe.Pointer(&test)) == 0x1 {
		nativeEndian = binary.LittleEndian
		return
	}
	nativeEndian = binary.BigEndian
}
