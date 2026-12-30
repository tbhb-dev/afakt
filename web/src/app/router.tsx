import type { RouteObject } from 'react-router'
import { Frame } from './frame'
import { RouteError } from './route-error'

export const routes: RouteObject[] = [{ path: '/', Component: Frame, errorElement: <RouteError /> }]
