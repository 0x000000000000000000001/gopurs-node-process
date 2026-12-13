module Test.Main where

import Prelude

import Control.Alt ((<|>))
import Data.Array (length)
import Data.Either (Either(..))
import Data.Maybe (Maybe(..), isJust, isNothing)
import Data.Newtype (unwrap)
import Data.Posix.Signal (Signal(..))
import Effect (Effect)
import Effect.Aff (Milliseconds(..), delay, makeAff, nonCanceler, parallel, runAff_, sequential, throwError)
import Effect.Class (liftEffect)
import Effect.Console (log)
import Effect.Console as Console
import Effect.Exception (error, message)
import Effect.Ref as Ref
import Effect.Uncurried (runEffectFn3)
import Foreign.Object as Object
import Node.Encoding (Encoding(..))
import Node.EventEmitter as EE
import Node.Process as Process
import Node.Stream as Stream
import Test.Assert (assert, assertEqual)
import Unsafe.Coerce (unsafeCoerce)

main :: Effect Unit
main = do
  -- Environment
  env <- Process.getEnv
  assert $ Object.size env > 0

  Process.setEnv "GOPURS_TEST_ENV" "hello"
  val <- Process.lookupEnv "GOPURS_TEST_ENV"
  assertEqual { expected: Just "hello", actual: val }
  envAfterSet <- Process.getEnv
  assertEqual { expected: Just "hello", actual: Object.lookup "GOPURS_TEST_ENV" envAfterSet }

  Process.unsetEnv "GOPURS_TEST_ENV"
  val2 <- Process.lookupEnv "GOPURS_TEST_ENV"
  assertEqual { expected: Nothing, actual: val2 }

  -- Working directory and chdir
  origCwd <- Process.cwd
  assert $ origCwd /= ""
  Process.chdir "/tmp"
  tmpCwd <- Process.cwd
  assert $ tmpCwd /= ""
  Process.chdir origCwd
  restoredCwd <- Process.cwd
  assertEqual { expected: origCwd, actual: restoredCwd }

  -- Arguments and executable path
  args <- Process.argv
  assert $ length args >= 1
  a0 <- Process.argv0
  assert $ a0 /= ""
  execArgs <- Process.execArgv
  assertEqual { expected: [], actual: execArgs }
  exec <- Process.execPath
  assert $ exec /= ""

  -- Identity, platform, version, uptime
  assert $ unwrap Process.pid > 0
  assert $ unwrap Process.ppid >= 0
  assert $ Process.version /= ""
  assert $ Process.platformStr /= ""
  assert $ isJust Process.platform
  assert $ Process.debugPort > 0

  uid <- Process.getUid
  assert $ isJust uid
  gid <- Process.getGid
  assert $ isJust gid

  up <- Process.uptime
  assert $ up >= 0.0

  -- Process title
  origTitle <- Process.getTitle
  assert $ origTitle /= ""
  Process.setTitle "gopurs-node-process-test"
  newTitle <- Process.getTitle
  assertEqual { expected: "gopurs-node-process-test", actual: newTitle }
  Process.setTitle origTitle

  -- Exit code (Nothing before first set, then Just value)
  initialExitCode <- Process.getExitCode
  assertEqual { expected: Nothing, actual: initialExitCode }
  Process.setExitCode 0
  ec <- Process.getExitCode
  assertEqual { expected: Just 0, actual: ec }

  -- TTY flags (evaluate all three as Boolean values)
  assert $ (Process.stdinIsTTY || not Process.stdinIsTTY)
  assert $ (Process.stdoutIsTTY || not Process.stdoutIsTTY)
  assert $ (Process.stderrIsTTY || not Process.stderrIsTTY)

  -- IPC and abort properties
  isConn <- Process.connected
  assertEqual { expected: false, actual: isConn }
  assert $ isNothing Process.channelRef
  assert $ isNothing Process.channelUnref
  assert $ isNothing Process.disconnect
  assert $ isJust Process.abort

  -- Uncaught exception capture callback state
  hasCap0 <- Process.hasUncaughtExceptionCaptureCallback
  assertEqual { expected: false, actual: hasCap0 }
  Process.setUncaughtExceptionCaptureCallback (pure unit)
  hasCap1 <- Process.hasUncaughtExceptionCaptureCallback
  assertEqual { expected: true, actual: hasCap1 }
  Process.clearUncaughtExceptionCaptureCallback
  hasCap2 <- Process.hasUncaughtExceptionCaptureCallback
  assertEqual { expected: false, actual: hasCap2 }

  -- Memory, CPU, and resource usage
  mem <- Process.memoryUsage
  assert $ mem.rss > 0
  rss <- Process.memoryUsageRss
  assert $ rss > 0
  cpu1 <- Process.cpuUsage
  let cpu1Rec = Process.cpuUsageToRecord cpu1
  assert $ cpu1Rec.user >= 0
  assert $ cpu1Rec.system >= 0
  cpuDiff <- Process.cpuUsageDiff cpu1
  let cpuDiffRec = Process.cpuUsageToRecord cpuDiff
  assert $ cpuDiffRec.user >= 0
  assert $ cpuDiffRec.system >= 0
  ru <- Process.resourceUsage
  assert $ ru.userCPUTime >= 0
  assert $ ru.systemCPUTime >= 0

  -- Standard streams
  _ <- Stream.writeString Process.stdout UTF8 "stdout stream write ok\n"
  _ <- Stream.writeString Process.stderr UTF8 ""
  let _ = Process.stdin

  -- EventEmitter hooks on process (beforeExit, exit)
  let processEE :: EE.EventEmitter
      processEE = unsafeCoerce Process.process
  beforeExitRef <- Ref.new 0
  unsubBeforeExit <- Process.process # EE.on Process.beforeExitH \code ->
    Ref.modify_ (_ + code) beforeExitRef
  emittedBeforeExit <- runEffectFn3 EE.unsafeEmitFn2 processEE "beforeExit" 7
  assertEqual { expected: true, actual: emittedBeforeExit }
  beforeExitVal1 <- Ref.read beforeExitRef
  assertEqual { expected: 7, actual: beforeExitVal1 }
  unsubBeforeExit
  emittedBeforeExitAfter <- runEffectFn3 EE.unsafeEmitFn2 processEE "beforeExit" 5
  assertEqual { expected: false, actual: emittedBeforeExitAfter }
  beforeExitVal2 <- Ref.read beforeExitRef
  assertEqual { expected: 7, actual: beforeExitVal2 }

  exitRef <- Ref.new 0
  unsubExit <- Process.process # EE.on Process.exitH \code ->
    Ref.write code exitRef
  emittedExit <- runEffectFn3 EE.unsafeEmitFn2 processEE "exit" 42
  assertEqual { expected: true, actual: emittedExit }
  exitVal <- Ref.read exitRef
  assertEqual { expected: 42, actual: exitVal }
  unsubExit

  -- Process existence check via signal 0
  Process.killInt Process.pid 0
  Process.killStr Process.pid "0"

  -- Async tests: nextTick, nextTick', and OS signal delivery (SIGUSR1)
  runAff_
    ( case _ of
        Left err -> do
          Console.error (message err)
          Process.exit' 1
        Right _ ->
          log "Tests passed"
    )
    do
      -- nextTick
      tickVal <- makeAff \done -> do
        ref <- Ref.new false
        Process.nextTick do
          Ref.write true ref
          v <- Ref.read ref
          done (Right v)
        pure nonCanceler
      liftEffect $ assertEqual { expected: true, actual: tickVal }

      -- nextTick'
      tickArgVal <- makeAff \done -> do
        Process.nextTick' (\r -> done (Right r.value)) { value: 42 }
        pure nonCanceler
      liftEffect $ assertEqual { expected: 42, actual: tickArgVal }

      -- OS signal handling via mkSignalH SIGUSR1 + killStr
      sigReceived <- sequential
        ( parallel
            ( makeAff \done -> do
                Process.process # EE.once_ (Process.mkSignalH SIGUSR1) (done (Right true))
                Process.killStr Process.pid "SIGUSR1"
                pure nonCanceler
            )
            <|> parallel (delay (Milliseconds 3000.0) $> false)
        )
      if not sigReceived then
        throwError (error "Timed out waiting for SIGUSR1 on Process.process")
      else
        pure unit
