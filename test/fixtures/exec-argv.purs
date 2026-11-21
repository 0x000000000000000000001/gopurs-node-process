-- @dependencies: assert prelude effect console arrays node-process
module Main where

import Prelude

import Data.Array (drop)
import Effect (Effect)
import Effect.Console (log)
import Node.Process (argv, execArgv)
import Test.Assert (assertEqual)

main :: Effect Unit
main = do
  options <- execArgv
  assertEqual { expected: [], actual: options }
  again <- execArgv
  assertEqual { expected: [], actual: again }
  arguments <- argv
  assertEqual
    { expected: [ "--no-warnings", "application-argument" ]
    , actual: drop 1 arguments
    }
  log "Native execArgv: empty engine options, application arguments preserved"
